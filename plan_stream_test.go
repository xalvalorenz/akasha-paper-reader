package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
)

const syntheticTerminal = `{"type":"response.completed","sequence_number":3,"response":{"status":"completed","output":[{"type":"reasoning","summary":[]},{"type":"message","role":"assistant","status":"completed","phase":"final_answer","content":[{"type":"output_text","text":"七分支"}]}]}}`
const syntheticQuota = `{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"PRIVATE-CANARY"}}`
const syntheticSSE = "data: " + syntheticTerminal + "\n\n"

func TestPlan131StreamingCompatibility(t *testing.T) {
	for _, ct := range []string{"Text/Event-Stream; Charset=UTF-8", "", "application/octet-stream", "text/plain", "application/json"} {
		for idx, sep := range []string{"\n", "\r", "\r\n"} {
			t.Run(fmt.Sprintf("type=%s-sep%d", ct, idx), func(t *testing.T) {
				outgoing := 0
				prefix := "\ufeff\n: heartbeat\n\nretry: 1\nid: PRIVATE-CANARY\nevent: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\ndata: \"sequence_number\":1,\"delta\":\"ignored\"}\n\nevent: response.completed\n"
				raw := strings.ReplaceAll(prefix+syntheticSSE, "\n", sep)
				p := planClient{planFakeTransport(func(r *http.Request) (*http.Response, error) {
					outgoing++
					defer r.Body.Close()
					if r.GetBody != nil || r.Header.Get("Last-Event-ID") != "" {
						t.Fatal("replay enabled")
					}
					res := planReply(200, ct, "")
					if ct == "" {
						res.Header.Del("Content-Type")
					}
					res.Body = io.NopCloser(iotest.OneByteReader(strings.NewReader(raw)))
					return res, nil
				})}
				out, err := p.read(context.Background(), "FAKE-ONLY", "fixture", "synthetic", nil)
				if err != nil || out != "七分支" || outgoing != 1 {
					t.Fatalf("expected exactly one valid terminal: %v; calls %d", err, outgoing)
				}
			})
		}
	}
}

func TestPlan131Diagnostics(t *testing.T) {
	const sse = "text/event-stream"
	const js = "application/json"
	const page = " \n<!DOCTYPE html><title>PRIVATE-CANARY</title>"
	const fragment = "data: {\"type\":\"response.output_text.delta\",\"sequence_number\":3,\"delta\":\"PRIVATE-CANARY\"}\n\n"
	for _, v := range []struct {
		name           string
		status         int
		ct, body, want string
	}{
		{"missing-header-empty", 200, "", "", "empty"},
		{"html", 200, "text/html", page, "html"},
		{"html-spoof", 200, sse, page, "html"},
		{"html-denies", 200, "text/html", syntheticSSE, "html"},
		{"wrong-charset", 200, sse + "; charset=iso-8859-1", syntheticSSE, "media"},
		{"conflict", 200, sse, syntheticSSE, "media"},
		{"malformed-type", 200, "?!!", syntheticSSE, "media"},
		{"unknown-type", 200, "application/PRIVATE-CANARY", syntheticSSE, "media"},
		{"oversize-json", 200, js, "{" + strings.Repeat("x", problemLimit+128), "non_stream"},
		{"json-even-with-final", 200, js, syntheticTerminal, "non_stream"},
		{"json-despite-sse", 200, sse, syntheticTerminal, "non_stream"},
		{"partial-json", 200, "", `{"error":`, "invalid_json"},
		{"quota", 200, js, syntheticQuota, "usage_limit"},
		{"detail-untrusted", 200, js, `{"detail":"subscription_sharing_usage_limit_exceeded PRIVATE-CANARY"}`, "upstream_error"},
		{"auth", 401, js, `{"error":{"code":"PRIVATE-CANARY"}}`, "authorization"},
		{"denied", 403, js, "{}", "forbidden"},
		{"forbidden-scope", 403, js, `{"error":{"code":"chatpass_v2_scope_not_authorized"}}`, "permission"},
		{"proxy", 407, "text/html", page, "proxy_auth"},
		{"request-size", 413, "text/plain", "", "size"},
		{"invalid-param", 422, js, `{"error":{"param":"input[0].PRIVATE-CANARY","message":"PRIVATE-CANARY"}}`, "request"},
		{"rate-unspecified", 429, js, "{}", "limited"},
		{"rate-explicit", 429, js, `{"error":{"code":"rate_limit_exceeded"}}`, "rate"},
		{"quota-explicit", 429, js, syntheticQuota, "usage_limit"},
		{"usage-unavailable", 503, js, `{"error":{"code":"subscription_sharing_usage_unavailable"}}`, "usage_unknown"},
		{"image", 400, js, `{"error":{"code":"image_too_large","param":"input[0].content[2].image_url"}}`, "image"},
		{"gateway", 502, "text/html", page, "gateway"},
		{"unavailable", 503, js, "{}", "unavailable"},
		{"gateway-timeout", 504, "text/html", page, "gateway"},
		{"redirect", 307, js, syntheticQuota, "redirect"},
		{"other-success", 206, sse, syntheticSSE, "unexpected_status"},
		{"cut-before-blank", 200, sse, strings.TrimSuffix(syntheticSSE, "\n"), "truncated"},
		{"cut-data", 200, sse, "data: {", "truncated"},
		{"delta-only", 200, sse, fragment, "truncated"},
		{"done", 200, sse, fragment + "data: [DONE]\n\n", "truncated"},
		{"bad-json", 200, sse, "data: {\n\n", "malformed"},
		{"bad-sequence", 200, sse, fragment + syntheticSSE, "sequence"},
		{"backwards", 200, sse, strings.Replace(fragment, "3", "4", 1) + syntheticSSE, "sequence"},
		{"missing-object", 200, sse, "data: {\"type\":\"response.completed\"}\n\n", "malformed"},
		{"false-final", 200, sse, strings.Replace(syntheticSSE, `"status":"completed"`, `"status":"incomplete"`, 1), "malformed"},
		{"no-final-output", 200, sse, strings.Replace(syntheticSSE, "output_text", "unknown", 1), "no_output"},
		{"wrong-role", 200, sse, strings.Replace(syntheticSSE, "assistant", "user", 1), "malformed"},
		{"refusal", 200, sse, strings.Replace(syntheticSSE, "output_text", "refusal", 1), "refusal"},
		{"untrusted-output", 200, sse, strings.Replace(syntheticSSE, "七分支", "PRIVATE-CANARY", 1), "unsafe"},
		{"wrong-event", 200, sse, "event: response.failed\n" + syntheticSSE, "malformed"},
		{"failed-quota", 200, sse, "data: {\"type\":\"response.failed\",\"response\":" + syntheticQuota + "}\n\n" + syntheticSSE, "usage_limit"},
		{"failed-unknown", 200, sse, "data: {\"type\":\"response.failed\",\"response\":{\"error\":{\"code\":\"PRIVATE-CANARY\"}}}\n\n", "upstream_error"},
		{"error-event", 200, sse, "data: " + syntheticQuota + "\n\n", "usage_limit"},
		{"failed-unavailable", 200, sse, "data: {\"type\":\"error\",\"code\":\"subscription_sharing_usage_unavailable\"}\n\n", "usage_unknown"},
		{"incomplete", 200, sse, "data: {\"type\":\"response.incomplete\"}\n\n", "incomplete"},
		{"output-cap", 200, sse, "data: {\"type\":\"response.incomplete\",\"response\":{\"incomplete_details\":{\"reason\":\"max_output_tokens\"}}}\n\n", "output_limit"},
		{"server-cancel", 200, sse, "data: {\"type\":\"response.cancelled\"}\n\n", "cancelled"},
	} {
		t.Run(v.name, func(t *testing.T) {
			n := 0
			client := planClient{planFakeTransport(func(r *http.Request) (*http.Response, error) {
				n++
				defer r.Body.Close()
				res := planReply(v.status, v.ct, v.body)
				if v.name == "conflict" {
					res.Header.Add("Content-Type", "text/html")
				}
				res.Header.Set("Location", "https://example.invalid/PRIVATE-CANARY")
				res.Header.Set("X-Request-Id", "PRIVATE-CANARY")
				return res, nil
			})}
			text, err := client.read(context.Background(), "PRIVATE-CANARY", "model", "SYNTHETIC", nil)
			var problem *planIssue
			if n != 1 || text != "" || !errors.As(err, &problem) || problem.category != v.want {
				t.Fatalf("want %s, saw %v, calls %d", v.want, err, n)
			}
			if strings.Contains(err.Error(), "PRIVATE-CANARY") || len(problem.diagnostic) > 180 || !strings.Contains(problem.diagnostic, "stage=responses HTTP ") || !strings.Contains(problem.diagnostic, "result="+v.want) {
				t.Fatal("unsafe or incomplete diagnostic")
			}
			if strings.Contains(err.Error(), "settings/usage") != (v.want == "usage_limit") {
				t.Fatal("invalid usage advice")
			}
		})
	}
}

func TestPlan131BoundsAndTermination(t *testing.T) {
	ctx := context.Background()
	m := planMeta{stage: "responses", status: 200, media: "sse"}
	for _, raw := range []string{"data: " + strings.Repeat("a", maxPlanEvent+2) + "\n\n", strings.Replace(syntheticSSE, "七分支", strings.Repeat("b", planOutputBytes+1), 1)} {
		value, err := m.consume(ctx, strings.NewReader(raw), "fixture")
		var issue *planIssue
		if value != "" || !errors.As(err, &issue) || issue.category != "response_size" {
			t.Fatalf("size cap: %v", err)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	p := planClient{planFakeTransport(func(*http.Request) (*http.Response, error) { t.Fatal("request after cancellation"); return nil, nil })}
	if _, err := p.read(cancelled, "fixture", "model", "text", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, underlying := range []error{context.DeadlineExceeded, errors.New("PRIVATE-CANARY")} {
		p = planClient{planFakeTransport(func(*http.Request) (*http.Response, error) { return nil, underlying })}
		_, err := p.read(ctx, "fixture", "model", "text", nil)
		var issue *planIssue
		if !errors.As(err, &issue) || strings.Contains(err.Error(), "PRIVATE-CANARY") || (issue.category == "timeout") != errors.Is(underlying, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	}
	p = planClient{planFakeTransport(func(*http.Request) (*http.Response, error) {
		return planReply(200, "application/json", `{"bad":"PRIVATE-CANARY"}`), nil
	})}
	_, err := p.models(ctx, "fixture")
	if err == nil || !strings.Contains(err.Error(), "stage=models") || !strings.Contains(err.Error(), "catalog_invalid") || strings.Contains(err.Error(), "PRIVATE-CANARY") {
		t.Fatal(err)
	}
}
