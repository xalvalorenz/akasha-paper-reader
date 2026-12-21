package main

// Every request in these tests uses an in-memory fake transport. No external
// account, browser, live API or saved credential is involved.
import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type planFakeTransport func(*http.Request) (*http.Response, error)

func (f planFakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func planReply(status int, kind, data string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {kind}, "X-Request-Id": {"req_example"}}, Body: io.NopCloser(strings.NewReader(data))}
}

func TestPlanCatalogAndInference(t *testing.T) {
	n := 0
	p := planClient{transport: planFakeTransport(func(r *http.Request) (*http.Response, error) {
		n++
		if r.Header.Get("Authorization") != "Bearer MOCK" {
			t.Fatal("wrong authorization scheme")
		}
		if n == 1 {
			if r.Method != "GET" || r.URL.String() != "https://api.openai.com/v1/models" {
				t.Fatal("wrong model endpoint")
			}
			return planReply(200, "application/json", `{"models":[{"visibility":"list","slug":"b","display_name":"Model B"},{"visibility":"hidden","slug":"c"},{"visibility":"list","slug":"a","display_name":"Model A"}]}`), nil
		}
		if r.Method != "POST" || r.URL.String() != "https://api.openai.com/v1/responses" || r.Header.Get("Accept") != "text/event-stream" {
			t.Fatal("wrong responses endpoint")
		}
		defer r.Body.Close()
		var body, expected Map
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Fatal("malformed body")
		}
		_ = json.Unmarshal([]byte(`{"model":"b","store":false,"stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"Read"},{"type":"input_image","image_url":"data:image/jpeg;base64,/9j/"}]}]}`), &expected)
		if !reflect.DeepEqual(body, expected) {
			t.Fatal("unexpected request sent")
		}
		stream := ": heartbeat\r\n\r\nevent: response.output_text.delta\r\ndata: {\"type\":\"response.output_text.delta\",\r\ndata: \"delta\":\"working\"}\r\n\r\n" +
			`data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","phase":"commentary","content":[{"type":"output_text","text":"ignore"}]},{"type":"message","phase":"final_answer","content":[{"type":"output_text","text":"final"}]}]}}

`
		return planReply(200, "text/event-stream; charset=utf-8", stream), nil
	})}
	got, err := p.models(context.Background(), "MOCK")
	if err != nil || !reflect.DeepEqual(got, Map{"models": []Map{{"id": "b", "label": "Model B"}, {"id": "a", "label": "Model A"}}}) {
		t.Fatalf("models: %v %v", got, err)
	}
	out, err := p.read(context.Background(), "MOCK", "b", "Read", [][]byte{{0xff, 0xd8, 0xff}})
	if err != nil || out != "final" || n != 2 {
		t.Fatalf("inference: %q %v", out, err)
	}
}

func TestPlanFailureAndRedaction(t *testing.T) {
	for _, test := range []struct {
		status     int
		body, want string
	}{
		{401, `{"detail":"MOCK"}`, "detail"},
		{403, `{"error":{"code":"subscription_sharing_user_not_eligible","message":"MOCK"}}`, "工作区"},
		{400, `{"error":{"code":"subscription_sharing_unsupported_capability","param":"input[0].content","message":"MOCK"}}`, "input[0].content"},
		{429, `{"error":{"code":"subscription_sharing_usage_limit_exceeded"}}`, "settings/usage"},
		{503, `<html>MOCK</html>`, "已保留授权"},
		{302, `{}`, "HTTP 302"},
	} {
		n := 0
		p := planClient{planFakeTransport(func(r *http.Request) (*http.Response, error) {
			n++
			resp := planReply(test.status, "application/json", test.body)
			if test.status == 302 {
				resp.Header.Set("Location", "https://example.invalid/redirect")
			}
			return resp, nil
		})}
		_, err := p.models(context.Background(), "MOCK")
		if n != 1 || err == nil || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "req_example") || !strings.Contains(err.Error(), "ref=") || strings.Contains(err.Error(), "MOCK") || errors.Is(err, errPlanUnauthorized) != (test.status == 401) {
			t.Fatalf("status %d error %v calls %d", test.status, err, n)
		}
	}
}
func TestPlanStreamTerminalRequired(t *testing.T) {
	readStream := func(s string) (string, error) {
		return (planMeta{stage: "responses", media: "sse", status: 200}).consume(context.Background(), strings.NewReader(s), "MOCK")
	}
	delta := `data: {"type":"response.output_text.delta","delta":"first"}

data: {"type":"response.output_text.delta","delta":" second"}

`
	for _, test := range []struct{ end, want string }{
		{"", "中断"},
		{"[DONE]", "中断"},
		{"invalid", "中断"},
		{`{"type":"response.incomplete"}`, "未完成"},
		{`{"type":"error","code":"context_length_exceeded","message":"MOCK"}`, "范围"},
		{`{"type":"response.failed","response":{"error":{"code":"subscription_sharing_usage_limit_exceeded"}}}`, "settings/usage"},
		{`{"type":"response.failed","response":{"error":{"code":"subscription_sharing_usage_unavailable"}}}`, "已保留授权"},
		{`{"type":"response.completed","response":{"status":"failed"}}`, "中断"},
		{`{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"refusal"}]}]}}`, "核查"},
	} {
		text, err := readStream(delta + "data: " + test.end + "\n\n")
		if err == nil || text != "" || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "MOCK") {
			t.Fatalf("response %q error %v", text, err)
		}
	}
	// A bare completion marker after deltas is not evidence that all output
	// arrived. 1.3.0 treated it as success. 1.3.1 requires the terminal object.
	text, err := readStream(delta + "data: " + `{"type":"response.completed"}` + "\n\n")
	if err == nil || text != "" {
		t.Fatal("accepted a partial answer without terminal output")
	}
}
func TestPlanValidationBeforeSending(t *testing.T) {
	p := planClient{planFakeTransport(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected outbound request"); return nil, nil })}
	if _, err := p.models(context.Background(), ""); err == nil {
		t.Fatal("no access token")
	}
	for _, imageSet := range [][][]byte{make([][]byte, 25), {[]byte("not jpeg")}} {
		if _, err := p.read(context.Background(), "MOCK", "example", "read", imageSet); err == nil {
			t.Fatal("bad images")
		}
	}
}
