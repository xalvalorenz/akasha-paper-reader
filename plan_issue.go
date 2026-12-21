package main

// Everything released to the UI is a local enum, fixed message, bounded
// protocol field, or short one-way reference. Never log a provider response.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

type planIssue struct {
	message, category, diagnostic string
	cause                         error
}

func (e *planIssue) Error() string { return e.message + "（" + e.diagnostic + "）" }
func (e *planIssue) Unwrap() error { return e.cause }

type planMeta struct {
	stage, media, ref string
	status            int
}

func responseMeta(stage string, r *http.Response) planMeta {
	m := planMeta{stage: stage, media: "other", status: r.StatusCode}
	values := r.Header.Values("Content-Type")
	switch {
	case len(values) == 0 || (len(values) == 1 && strings.TrimSpace(values[0]) == ""):
		m.media = "missing"
	case len(values) > 1:
		m.media = "conflict"
	default:
		kind, params, err := mime.ParseMediaType(values[0])
		switch {
		case err != nil:
			m.media = "invalid"
		case kind == "text/html" || kind == "application/xhtml+xml":
			m.media = "html"
		case params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") && !strings.EqualFold(params["charset"], "utf8"):
			m.media = "charset"
		case kind == "text/event-stream":
			m.media = "sse"
		case kind == "application/json" || strings.HasSuffix(kind, "+json"):
			m.media = "json"
		case kind == "text/plain":
			m.media = "plain"
		case kind == "application/octet-stream":
			m.media = "binary"
		}
	}
	// A gateway can reflect arbitrary values into x-request-id. A digest lets a
	// user compare local reports without copying the original identifier.
	if id := r.Header.Get("x-request-id"); id != "" && len(id) <= 256 {
		h := sha256.Sum256([]byte(id))
		m.ref = fmt.Sprintf("%x", h[:6])
	}
	return m
}
func (m planMeta) issue(category, message string, fields ...string) error {
	d := []string{"stage=" + m.stage}
	if m.status != 0 {
		d = append(d, fmt.Sprintf("HTTP %d", m.status))
	}
	if m.media != "" {
		d = append(d, "type="+m.media)
	}
	d = append(d, "result="+category)
	if m.ref != "" {
		fields = append(fields, "ref="+m.ref)
	}
	diag := strings.Join(d, " ")
	for _, v := range fields {
		if v != "" && len(diag)+1+len(v) <= 180 {
			diag += " " + v
		}
	}
	e := &planIssue{category: category, diagnostic: diag, message: message}
	if m.status == 401 {
		e.cause = errPlanUnauthorized
	}
	return e
}
func (m planMeta) transport(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return m.issue("timeout", "等待服务响应超时。无法确认远端是否已处理，未自动重发")
	}
	return m.issue("transport", "未取得完整的 HTTP 响应，无法判断原因。没有自动重发")
}

type planProblem struct {
	Code  string `json:"code"`
	Param string `json:"param"`
}

var planParam = regexp.MustCompile(`^(?:model|input|stream|store|instructions|tools)(?:\[[0-9]{1,4}\]|\.(?:[0-9]{1,4}|type|text|content|image_url|role|detail|name|file_data|file_id))*$`)

// Only structured, known codes are actionable. A message, detail string,
// HTTP 429 or a generic rate_limit_exceeded is not proof of plan exhaustion.
func (m planMeta) failure(shape string, p planProblem) error {
	category, reason := "", ""
	if m.status >= 200 && m.status < 400 && m.status != 200 {
		// Redirect bodies and other success statuses cannot assert failure codes.
		p = planProblem{}
	}
	switch p.Code {
	case "subscription_sharing_usage_limit_exceeded":
		category, reason = "usage_limit", "服务明确报告本次适用的用量限制。无法据此判断周额度是否用尽或何时重置。可在 https://chatgpt.com/settings/usage 查看"
	case "subscription_sharing_usage_unavailable":
		category, reason = "usage_unknown", "服务暂时无法核实用量，已保留授权。不能据此判断余额"
	case "subscription_sharing_user_unavailable":
		category, reason = "account_unavailable", "服务暂时无法核实账号或工作区，已保留授权"
	case "subscription_sharing_user_not_eligible":
		category, reason = "ineligible", "所选账号、工作区或适用政策不允许此套餐调用，请使用手动精读"
	case "subscription_sharing_unsupported_capability":
		category, reason = "unsupported", "服务报告不支持某项输入或功能。请核对所选模型与材料类型"
	case "subscription_sharing_route_not_supported":
		category, reason = "route", "当前授权不支持此请求路径，请保留手动模式"
	case "subscription_sharing_invalid_user":
		category, reason = "identity", "服务未能验证订阅身份，请核对所选账号"
	case "chatpass_v2_scope_not_authorized", "chatpass_v2_invalid_authorization_context":
		category, reason = "permission", "服务未接受当前套餐使用权限，请核对授权"
	case "context_length_exceeded", "input_too_large", "request_too_large", "max_output_tokens":
		category, reason = "size", "服务报告输入或输出超出范围，可缩短材料或拆分问题"
	case "model_not_found", "model_not_available", "unsupported_model":
		category, reason = "model", "此模型当前不可用，请重新获取模型目录"
	case "rate_limit_exceeded":
		category, reason = "rate", "请求受到速率限制。不能据此判断套餐余额"
	case "invalid_image", "invalid_image_format", "invalid_image_url", "image_too_large", "unsupported_image_media_type":
		category, reason = "image", "服务报告图像输入异常，请核对格式或大小"
	}
	fields := []string{"shape=" + shape}
	if category != "" {
		fields = append(fields, "code="+p.Code)
	}
	if len(p.Param) <= 48 && planParam.MatchString(p.Param) {
		fields = append(fields, "param="+p.Param)
	}
	if category == "" {
		switch m.status {
		case 200:
			category, reason = "upstream_error", "服务返回错误信息，未取得可用结果。没有足够信息判断原因"
		case 400, 422:
			category, reason = "request", "服务未接受本次请求，未提供可识别的具体原因"
		case 401:
			category, reason = "authorization", errPlanUnauthorized.Error()
		case 403:
			category, reason = "forbidden", "请求被拒绝，请核对账号、工作区与访问权限"
		case 407:
			category, reason = "proxy_auth", "HTTP 407 要求代理身份验证，请联系网络管理员"
		case 413:
			category, reason = "size", "HTTP 413 表示请求体过大"
		case 429:
			category, reason = "limited", "HTTP 429 表示请求受到限制，未提供可识别的具体限制类型"
		case 502, 504:
			category, reason = "gateway", "网关请求失败或超时，无法确定服务是否已处理"
		case 503:
			category, reason = "unavailable", "服务暂不可用或未开放，已保留授权"
		default:
			switch {
			case m.status >= 300 && m.status < 400:
				category, reason = "redirect", "服务返回重定向，应用没有跟随该地址"
			case m.status >= 200 && m.status < 300:
				category, reason = "unexpected_status", "未收到预期的 HTTP 200 响应，不采用本次结果"
			default:
				category, reason = "http_error", "请求未完成，请查看 HTTP 状态"
			}
		}
	}
	if shape == "html" {
		reason += "。收到 HTML 页面，页面来源无法确定"
	}
	return m.issue(category, reason, fields...)
}

const problemLimit = 64 << 10

// Decode one complete, bounded object only. Don't regex-scan untrusted text
// for a quota code. Even a correctly shaped success JSON is not an SSE event.
func inspectProblem(data []byte) (string, planProblem) {
	b := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(b) == 0 {
		return "empty", planProblem{}
	}
	if b[0] == '<' {
		s := strings.ToLower(string(b[:min(len(b), 128)]))
		for _, prefix := range []string{"<!doctype html", "<html", "<body", "<head", "<title"} {
			if strings.HasPrefix(s, prefix) {
				return "html", planProblem{}
			}
		}
		return "markup", planProblem{}
	}
	if b[0] != '{' && b[0] != '[' {
		return "other", planProblem{}
	}
	if len(b) > problemLimit {
		return "json_large", planProblem{}
	}
	var v struct {
		Error    json.RawMessage `json:"error"`
		Detail   json.RawMessage `json:"detail"`
		Type     string          `json:"type"`
		Status   string          `json:"status"`
		Response *struct {
			Error *planProblem `json:"error"`
		} `json:"response"`
		planProblem
	}
	if !utf8.Valid(b) || !json.Valid(b) {
		return "json_invalid", planProblem{}
	}
	if json.Unmarshal(b, &v) != nil {
		return "json", planProblem{}
	}
	if len(v.Error) > 0 && string(v.Error) != "null" {
		var p planProblem
		if json.Unmarshal(v.Error, &p) != nil {
			p = planProblem{}
		}
		return "error", p
	}
	if v.Detail != nil {
		return "detail", planProblem{}
	}
	if v.Response != nil && v.Response.Error != nil {
		return "response.error", *v.Response.Error
	}
	if v.Type == "error" || v.Type == "response.failed" || v.Status == "failed" {
		return "error", v.planProblem
	}
	return "json", planProblem{}
}
func (m planMeta) nonStream(ctx context.Context, body io.Reader) error {
	b, err := io.ReadAll(io.LimitReader(body, problemLimit+1))
	if ctx.Err() != nil {
		return m.transport(ctx, ctx.Err())
	}
	if err != nil {
		if m.status != 200 {
			return m.failure("unreadable", planProblem{})
		}
		return m.transport(ctx, err)
	}
	shape, p := inspectProblem(b)
	if m.status != 200 {
		return m.failure(shape, p)
	}
	if m.stage == "models" && shape != "html" && shape != "error" && shape != "response.error" && shape != "detail" {
		return m.issue("catalog_invalid", "本次响应没有可识别的模型目录，未提交论文正文", "shape="+shape)
	}
	switch shape {
	case "html":
		return m.issue("html", "收到 HTML 页面，无法确认是服务、中间网关还是其他环节产生的页面")
	case "markup":
		return m.issue("markup", "收到标记文档，无法作为精读事件处理")
	case "empty":
		return m.issue("empty", "HTTP 200 的响应体为空，未收到模型结果")
	case "error", "response.error", "detail":
		return m.failure(shape, p)
	case "json":
		return m.issue("non_stream", "收到普通 JSON，未收到可确认完成的事件流。未采用该结果", "shape=json")
	case "json_invalid":
		return m.issue("invalid_json", "响应疑似 JSON，但格式不完整或无效，未采用该结果")
	case "json_large":
		return m.issue("non_stream", "响应以 JSON 开头，超过错误诊断读取上限，未采用该结果")
	default:
		return m.issue("non_stream", "收到的内容不符合事件流格式，原因尚未确定", "shape=other")
	}
}
