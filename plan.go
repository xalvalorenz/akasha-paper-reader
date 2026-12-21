package main

// This optional personal-client route is independent of the ChatGPT desktop
// application. Only explicitly authorized OAuth access tokens may be passed
// in. See https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference
// and https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations.
import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	planModelEndpoint     = "https://api.openai.com/v1/models"
	planInferenceEndpoint = "https://api.openai.com/v1/responses"
	planOutputBytes       = 4 << 20
)

var errPlanUnauthorized = errors.New("服务未接受当前授权，请核对所选账号和套餐权限")

// Only tests inject a fake transport. Neither the UI nor a settings file can
// substitute a base URL or turn an authorization failure into a billable call.
type planClient struct{ transport http.RoundTripper }

func planModels(ctx context.Context, access string) (Map, error) {
	return planClient{}.models(ctx, access)
}
func planRead(ctx context.Context, access, model, prompt string, images [][]byte) (string, error) {
	return planClient{}.read(ctx, access, model, prompt, images)
}

func (p planClient) request(ctx context.Context, access string, body []byte) (*http.Response, error) {
	if strings.TrimSpace(access) == "" || strings.ContainsAny(access, "\r\n\t ") {
		return nil, errors.New("请先在设置里授权使用 ChatGPT 套餐")
	}
	method, url, accept, limit := http.MethodGet, planModelEndpoint, "application/json", 45*time.Second
	if body != nil {
		method, url, accept, limit = http.MethodPost, planInferenceEndpoint, "text/event-stream", 15*time.Minute
	}
	r, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("无法创建 ChatGPT 请求")
	}
	stage := "models"
	if body != nil {
		stage = "responses"
		// Do not provide a replayable body to the HTTP stack.
		r.GetBody = nil
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+access)
	r.Header.Set("Accept", accept)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	// Refuse both cross-host and same-host redirects. An authorized request
	// must only reach the documented endpoint and URL.
	c := &http.Client{Transport: p.transport, Timeout: limit, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(r)
	if err != nil {
		return nil, (planMeta{stage: stage}).transport(ctx, err)
	}
	if ctx.Err() != nil {
		res.Body.Close()
		return nil, ctx.Err()
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		return nil, responseMeta(stage, res).nonStream(ctx, res.Body)
	}
	return res, nil
}

func (p planClient) models(ctx context.Context, access string) (Map, error) {
	res, err := p.request(ctx, access, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var list struct {
		Models []struct {
			Slug       string `json:"slug"`
			Name       string `json:"display_name"`
			Visibility string `json:"visibility"`
		} `json:"models"`
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
	meta := responseMeta("models", res)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, meta.transport(ctx, err)
	}
	if len(data) > 8<<20 {
		return nil, meta.issue("catalog_large", "模型目录超过本机读取上限")
	}
	if shape, pr := inspectProblem(data); shape == "error" || shape == "detail" || shape == "response.error" {
		return nil, meta.failure(shape, pr)
	}
	if meta.media == "html" || meta.media == "conflict" || json.Unmarshal(data, &list) != nil || list.Models == nil {
		return nil, meta.nonStream(ctx, bytes.NewReader(data))
	}
	models := []Map{}
	seen := map[string]bool{}
	for _, m := range list.Models {
		if m.Visibility != "list" || strings.TrimSpace(m.Slug) == "" || len(m.Slug) > 256 || seen[m.Slug] {
			continue
		}
		if strings.TrimSpace(m.Name) == "" {
			m.Name = m.Slug
		}
		if len(m.Name) > 512 || strings.Contains(m.Slug, access) || strings.Contains(m.Name, access) {
			continue
		}
		seen[m.Slug] = true
		models = append(models, Map{"id": m.Slug, "label": m.Name})
	}
	if len(models) == 0 {
		return nil, meta.issue("no_models", "当前账户未返回可选模型。请检查工作区和套餐授权，或改用手动精读")
	}
	return Map{"models": models}, nil
}

func (p planClient) read(ctx context.Context, access, model, prompt string, images [][]byte) (string, error) {
	if strings.TrimSpace(model) == "" || len(model) > 256 {
		return "", errors.New("请先从当前账户的模型列表中选择模型")
	}
	if strings.TrimSpace(prompt) == "" || len(prompt) > 2<<20 || !utf8.ValidString(prompt) {
		return "", errors.New("阅读材料为空或超过 2 MiB，请缩短范围或选择有文字的页面")
	}
	if len(images) > 24 {
		return "", errors.New("一次最多可附 24 张页面图像")
	}
	content := []Map{{"type": "input_text", "text": prompt}}
	size := 0
	for _, img := range images {
		size += len(img)
		if size > 24<<20 {
			return "", errors.New("页面图片合计超过 24 MiB，请缩小页码范围")
		}
		if http.DetectContentType(img) != "image/jpeg" {
			return "", errors.New("无法识别 JPEG 页面图像，请重新选择页面")
		}
		content = append(content, Map{"type": "input_image", "image_url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(img)})
	}
	b, err := json.Marshal(Map{
		"model": model, "stream": true, "store": false,
		"input": []Map{{"role": "user", "content": content}},
	})
	if err != nil {
		return "", errors.New("无法准备精读材料")
	}
	res, err := p.request(ctx, access, b)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	meta := responseMeta("responses", res)
	text, err := meta.consume(ctx, res.Body, access)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return text, err
}
