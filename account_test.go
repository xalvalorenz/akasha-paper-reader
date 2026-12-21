package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Link the actual routing, model selection, final stream and library code.
// Replace the entire network transport and credential store with test fixtures.
func TestPlanLibraryPipeline(t *testing.T) {
	siwcOffline(t)
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old; clearCatalog() }()
	root := t.TempDir()
	h, err := newHub(filepath.Join(root, "Papers"))
	if err != nil {
		t.Fatal(err)
	}
	b := siwcBook{Host: "urn:uuid:00000000-0000-4000-8000-000000000000", Active: "test", Accounts: []siwcProfile{{ID: "test", Subject: "example", Client: "fixture", Tokens: siwcSet{Access: "ONLY_OFFLINE", Saved: time.Now().Unix(), Lifetime: 3600, Scope: "openid"}}}}
	if err := b.save(root); err != nil {
		t.Fatal(err)
	}
	sample, err := assets.ReadFile("sample/barron.json")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	http.DefaultTransport = planFakeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.String() {
		case planModelEndpoint:
			return planReply(200, "application/json", "{\"models\":[{\"visibility\":\"list\",\"slug\":\"fixture-model\",\"display_name\":\"offline\"}]}"), nil
		case planInferenceEndpoint:
			part := Map{"type": "output_text", "text": string(sample)}
			body, _ := json.Marshal(Map{"type": "response.completed", "response": Map{"status": "completed", "output": []Map{{"type": "message", "content": []Map{part}}}}})
			return planReply(200, "text/event-stream", "data: "+string(body)+"\n\n"), nil
		}
		t.Fatal("unexpected call")
		return nil, context.Canceled
	})
	ctx := context.Background()
	q := Request{Action: "plan-models", Profile: "test"}
	if _, e := h.run(ctx, q); e == nil || calls != 0 {
		t.Fatal("identity alone cannot invoke model catalog")
	}
	b.Accounts[0].Tokens.Scope = siwcScopes
	if e := b.save(root); e != nil {
		t.Fatal(e)
	}
	if _, e := h.run(ctx, q); e != nil {
		t.Fatal(e)
	}
	q.Action = "plan-read"
	q.Model = "not-listed"
	q.Prompt = "test"
	if _, e := h.run(ctx, q); e == nil || calls != 1 {
		t.Fatal("unconfirmed request left device")
	}
	q.Confirmed = true
	if _, e := h.run(ctx, q); e == nil || calls != 1 {
		t.Fatal("must respect catalog")
	}
	q.Model = "fixture-model"
	got, e := h.run(ctx, q)
	if e != nil || calls != 3 {
		t.Fatal("failed stream", e)
	}
	p, e := h.read("tensor")
	if e != nil {
		t.Fatal(e)
	}
	v, e := h.run(ctx, Request{Action: "apply", ID: p.ID, Mode: "plan", Raw: got.(Map)["text"].(string), Revision: p.Revision})
	if e != nil {
		t.Fatal(e)
	}
	saved := v.(Paper)
	if saved.Mode != "plan" || len(saved.Data.Branches) != 7 || saved.Revision != p.Revision+1 {
		t.Fatal("map not saved")
	}
	report, _ := h.run(ctx, Request{Action: "account-status"})
	blob, _ := json.Marshal(report)
	if strings.Contains(string(blob), "ONLY_OFFLINE") {
		t.Fatal("status must omit access tokens")
	}
}
