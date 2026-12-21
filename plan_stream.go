package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	maxPlanEvent  = 12 << 20
	maxPlanStream = 64 << 20
)

// Consume the same response once. No redirect, negotiation retry, JSON
// completion shortcut or second inference. A generic MIME header is tolerated
// only for actual SSE records with a complete Responses terminal object.
func (m planMeta) consume(ctx context.Context, r io.Reader, access string) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	in := bufio.NewReaderSize(r, 8192)
	// BOM may straddle several transport chunks. Do not wait for a large Peek
	// from a live stream whose first line is a short heartbeat.
	if b, _ := in.Peek(1); len(b) > 0 && b[0] == 0xef {
		if prefix, _ := in.Peek(3); bytes.Equal(prefix, []byte("\xef\xbb\xbf")) {
			in.Discard(3)
		}
	}
	for i := 0; ; i++ {
		if i >= 4096 {
			return "", m.issue("preamble", "响应开头的空行过长，无法确认为事件流")
		}
		c, err := in.ReadByte()
		if err == io.EOF {
			return "", m.issue("empty", "响应体为空，未收到模型结果")
		}
		if err != nil {
			return "", m.transport(ctx, err)
		}
		if c == '\n' || c == '\r' {
			continue
		}
		in.UnreadByte()
		if c == '{' || c == '[' || c == '<' || c == ' ' || c == '\t' {
			return "", m.nonStream(ctx, in)
		}
		if m.media == "html" {
			return "", m.issue("html", "响应标注为 HTML，无法确认其来源，未采用该内容")
		}
		switch m.media {
		case "sse", "missing", "plain", "binary", "json":
			// "json" can be a mislabelled stream. A bare JSON object/array was
			// routed to the error-only path above and can never produce an answer.
		case "conflict", "invalid", "charset", "other":
			return "", m.issue("media", "响应类型冲突、格式无效或不受支持，未采用该内容")
		default:
			return "", m.issue("media", "无法确认响应类型")
		}
		if c != ':' && c != 'e' && c != 'd' && c != 'i' && c != 'r' {
			return "", m.nonStream(ctx, in)
		}
		break
	}
	return m.events(ctx, in, access)
}

// Handle LF, CRLF and CR, including a CR split across reads. An unterminated
// line at EOF is deliberately discarded, as required by SSE dispatch rules.
func planLines(data []byte, atEOF bool) (int, []byte, error) {
	i := bytes.IndexAny(data, "\r\n")
	if i < 0 {
		if atEOF {
			return len(data), nil, nil
		}
		return 0, nil, nil
	}
	n := i + 1
	if data[i] == '\r' {
		if n == len(data) && !atEOF {
			return 0, nil, nil
		}
		if n < len(data) && data[n] == '\n' {
			n++
		}
	}
	return n, data[:i], nil
}

type planEvent struct {
	Type     string       `json:"type"`
	Code     string       `json:"code"`
	Param    string       `json:"param"`
	Error    *planProblem `json:"error"`
	Response *struct {
		Status     string       `json:"status"`
		Error      *planProblem `json:"error"`
		Incomplete *struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Output []struct {
			Type, Role, Phase, Status string
			Content                   []struct{ Type, Text string }
		} `json:"output"`
	} `json:"response"`
	Sequence *int64 `json:"sequence_number"`
}

func (m planMeta) malformed() error {
	return m.issue("malformed", "事件流格式异常或中断，未采用无法核实的结果")
}
func (m planMeta) tooLong() error {
	return m.issue("response_size", "响应超出本机安全读取上限，请缩小阅读范围")
}
func (m planMeta) interrupted() error {
	return m.issue("truncated", "事件流中断或缺少完整的完成事件，未使用部分内容")
}

// No accumulated deltas: the completed response is the sole source of
// assistant output. This excludes partial, tool, reasoning and commentary text.
func (m planMeta) accept(name string, data []byte, access string, last *int64) (string, bool, error) {
	if bytes.Equal(bytes.TrimSpace(data), []byte("[DONE]")) {
		return "", false, m.interrupted()
	}
	var e planEvent
	if !utf8.Valid(data) || json.Unmarshal(data, &e) != nil {
		return "", false, m.malformed()
	}
	if e.Type == "" {
		e.Type = name
	}
	if e.Type == "" && e.Error != nil {
		e.Type = "error"
	}
	if e.Type == "" || e.Type == "message" || (name != "" && name != "message" && name != e.Type) {
		return "", false, m.malformed()
	}
	if e.Sequence != nil {
		if *e.Sequence <= *last {
			return "", false, m.issue("sequence", "事件序号重复或逆序，已停止读取")
		}
		*last = *e.Sequence
	}
	if e.Error != nil || e.Response != nil && e.Response.Error != nil || e.Type == "error" || e.Type == "response.failed" || e.Type == "response.error" {
		problem := planProblem{Code: e.Code, Param: e.Param}
		shape := "error"
		if e.Type == "response.failed" || e.Type == "response.error" {
			shape = e.Type
		}
		if e.Error != nil {
			problem = *e.Error
		}
		if e.Response != nil && e.Response.Error != nil {
			problem = *e.Response.Error
		}
		return "", false, m.failure(shape, problem)
	}
	switch e.Type {
	case "response.incomplete":
		if e.Response != nil && e.Response.Incomplete != nil && e.Response.Incomplete.Reason == "max_output_tokens" {
			return "", false, m.issue("output_limit", "模型达到本次输出长度上限，未保存残缺结果。可缩小页码范围")
		}
		return "", false, m.issue("incomplete", "模型未完成回答，未采用部分内容")
	case "response.cancelled", "response.canceled":
		return "", false, m.issue("cancelled", "服务报告本次处理已取消，未采用部分内容")
	case "response.refusal.delta", "response.refusal.done":
		return "", false, m.issue("refusal", "模型拒绝本次请求，请核查所选材料")
	case "response.completed":
		a := e.Response
		if a == nil || a.Status != "completed" || a.Incomplete != nil {
			return "", false, m.malformed()
		}
		var out strings.Builder
		for _, item := range a.Output {
			if item.Type != "message" || item.Phase == "commentary" {
				continue
			}
			if (item.Role != "" && item.Role != "assistant") || (item.Status != "" && item.Status != "completed") ||
				(item.Phase != "" && item.Phase != "final_answer") {
				return "", false, m.malformed()
			}
			for _, part := range item.Content {
				if part.Type == "refusal" {
					return "", false, m.issue("refusal", "模型未提供所请求的内容，请核查材料")
				}
				if part.Type == "output_text" {
					if len(part.Text) > planOutputBytes-out.Len() {
						return "", false, m.tooLong()
					}
					out.WriteString(part.Text)
				}
			}
		}
		result := strings.TrimSpace(out.String())
		if result == "" {
			return "", false, m.issue("no_output", "已收到完成事件，但没有完整的回答正文。没有用临时片段拼接结果")
		}
		if access != "" && strings.Contains(result, access) {
			return "", false, m.issue("unsafe", "响应未通过隐私检查，已停止导入")
		}
		return result, true, nil
	}
	// Allow forward-compatible Responses progress events but do not accept
	// arbitrary object streams or use their data as output.
	if !strings.HasPrefix(e.Type, "response.") {
		return "", false, m.malformed()
	}
	return "", false, nil
}

func (m planMeta) events(ctx context.Context, r io.Reader, access string) (string, error) {
	limited := &io.LimitedReader{R: r, N: maxPlanStream}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 16<<10), maxPlanEvent+1)
	scanner.Split(planLines)
	var data bytes.Buffer
	name := ""
	last := int64(-1)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		line := scanner.Bytes()
		if len(line) == 0 {
			if data.Len() > 0 {
				value, done, err := m.accept(name, data.Bytes(), access, &last)
				if ctx.Err() != nil {
					return "", ctx.Err()
				}
				if done || err != nil {
					return value, err
				}
			}
			name = ""
			data.Reset()
			continue
		}
		if !utf8.Valid(line) {
			return "", m.malformed()
		}
		if line[0] == ':' {
			continue
		}
		key, value, _ := bytes.Cut(line, []byte(":"))
		value = bytes.TrimPrefix(value, []byte(" "))
		switch string(key) {
		case "data":
			if data.Len()+len(value)+1 > maxPlanEvent {
				return "", m.tooLong()
			}
			data.Write(value)
			data.WriteByte('\n')
		case "event":
			if len(value) > 128 {
				return "", m.malformed()
			}
			name = string(value)
		case "id", "retry":
			// Do not persist event IDs or honor SSE reconnect directives.
		default:
			// Reject a text or HTML preamble masquerading as an event stream.
			if line[0] == '<' {
				return "", m.issue("markup", "事件流中出现标记文档，已停止读取")
			}
			return "", m.malformed()
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if limited.N == 0 || errors.Is(scanner.Err(), bufio.ErrTooLong) {
		return "", m.tooLong()
	}
	if errors.Is(scanner.Err(), context.DeadlineExceeded) || errors.Is(scanner.Err(), context.Canceled) {
		return "", m.transport(ctx, scanner.Err())
	}
	return "", m.interrupted()
}
