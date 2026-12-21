package main

// No account, browser session, or paper is used here. Browser fixtures can
// make only a local loopback round trip. The service URLs are intercepted
// by in-memory RoundTrippers which cannot reach an external network.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func syntheticBook() siwcBook {
	p := siwcProfile{ID: "alpha", Subject: "local-fixture", Client: "example-client", Tokens: siwcSet{
		Access: "offline-access-1", Refresh: "offline-refresh-1", Identity: "offline-identity-1",
		Type: "Bearer", Scope: siwcScopes, Saved: time.Now().Unix(), Lifetime: 3600,
	}}
	return siwcBook{Host: siwcNewHost(), Active: p.ID, Accounts: []siwcProfile{p}}
}

func TestSIWCDeclineAndInstallIsolation(t *testing.T) {
	siwcOffline(t)
	baseA, baseB := t.TempDir(), t.TempDir()
	initial := syntheticBook()
	if err := initial.save(baseA); err != nil {
		t.Fatal(err)
	}
	observed := map[string]bool{}
	// Never follow the local redirect to the public identity provider.
	browser := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer browser.CloseIdleConnections()
	siwcOpenBrowser = func(ctx context.Context, local string) error {
		if !strings.HasPrefix(local, "http://127.0.0.1:") {
			t.Fatal("nonlocal browser request")
		}
		r, err := browser.Get(local)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		loc, err := r.Location()
		if err != nil {
			t.Fatal("missing redirect")
		}
		q := loc.Query()
		if q.Get("client_id") != siwcDynamic || q.Has("id_token_hint") {
			t.Fatal("new account reused another account")
		}
		for _, field := range []string{"state", "nonce", "code_challenge"} {
			v := q.Get(field)
			if len(v) < 43 || observed[v] {
				t.Fatal("reused authorization material")
			}
			observed[v] = true
		}
		target := q.Get("redirect_uri")
		if !strings.HasPrefix(target, "http://127.0.0.1:") {
			t.Fatal("nonlocal callback")
		}
		denial := url.Values{"state": {q.Get("state")}, "error": {"access_denied"}, "error_description": {"private-text"}, "code": {"untrusted"}}
		response, e := browser.Get(target + "?" + denial.Encode())
		if e != nil {
			t.Fatal(e)
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		if response.StatusCode != 400 || bytes.Contains(body, []byte("private-text")) {
			t.Fatal("callback reflected data")
		}
		return nil
	}
	// siwcOffline fails the test if even a token-exchange request is attempted.
	for _, root := range []string{baseA, baseB, baseB} {
		if _, err := siwcLogin(context.Background(), root, ""); err == nil || !strings.Contains(err.Error(), "拒绝") || strings.Contains(err.Error(), "private-text") {
			t.Fatal("bad decline")
		}
	}
	a, ea := siwcLoad(baseA)
	b, eb := siwcLoad(baseB)
	if ea != nil || eb != nil || a.Host != initial.Host || a.Host == b.Host || b.Host == "" || a.Active != initial.Active || a.Accounts[0].Tokens.Access != initial.Accounts[0].Tokens.Access || len(b.Accounts) != 0 {
		t.Fatal("declined account changed registration, or installation reused identity")
	}
}

func TestSIWCRefreshScopeAndAtomicRotation(t *testing.T) {
	siwcOffline(t)
	base := t.TempDir()
	b := syntheticBook()
	if e := b.save(base); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	for _, scope := range []string{"openid profile email", ""} {
		if e := b.save(base); e != nil {
			t.Fatal(e)
		}
		siwcHTTP.Transport = siwcMock(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != siwcTokenURL || r.ParseForm() != nil || r.Form.Has("scope") || r.Form.Get("client_id") != b.Accounts[0].Client {
				t.Fatal("invalid request")
			}
			payload, _ := json.Marshal(Map{"access_token": "offline-access-2", "refresh_token": "offline-refresh-2", "scope": scope, "expires_in": 3600, "token_type": "Bearer"})
			return planReply(200, "application/json", string(payload)), nil
		})
		if tok, err := siwcAccess(ctx, base, b.Active, true); tok != "" || !errors.Is(err, siwcErrScope) {
			t.Fatal("lost permission ignored")
		}
		saved, err := siwcLoad(base)
		if err != nil || len(saved.Accounts) != 1 {
			t.Fatal(err)
		}
		now := saved.Accounts[0].Tokens
		if now.Access != "offline-access-2" || now.Refresh != "offline-refresh-2" || now.Scope != scope || saved.Accounts[0].authorized() {
			t.Fatal("scope and credentials were not updated together")
		}
	}
	if e := b.save(base); e != nil {
		t.Fatal(e)
	}
	siwcHTTP.Transport = siwcMock(func(r *http.Request) (*http.Response, error) {
		return planReply(200, "application/json", `{"access_token":"offline-access-2","expires_in":3600,"token_type":"Bearer"}`), nil
	})
	if tok, e := siwcAccess(ctx, base, b.Active, true); tok != "" || e == nil {
		t.Fatal("missing replacement accepted")
	}
	if tok, e := siwcAccess(ctx, base, b.Active, false); tok != "" || !errors.Is(e, siwcErrLogin) {
		t.Fatal("spent credential reused")
	}
}

func TestSIWCLogoutPreservesOtherAccountAndClearsLocal(t *testing.T) {
	siwcOffline(t)
	base := t.TempDir()
	b := syntheticBook()
	other := b.Accounts[0]
	other.ID, other.Client, other.Tokens.Access, other.Tokens.Refresh, other.Tokens.Identity = "beta", "other-client", "offline-access-2", "offline-refresh-2", "offline-identity-2"
	b.Accounts = append(b.Accounts, other)
	if err := b.save(base); err != nil {
		t.Fatal(err)
	}
	calls := 0
	// A non-issuer discovery target must not receive any refresh token.
	siwcHTTP.Transport = siwcMock(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != siwcDiscovery {
			t.Fatal("invalid revocation destination")
		}
		return planReply(200, "application/json", `{"issuer":"https://auth.openai.com","revocation_endpoint":"https://example.invalid/revoke"}`), nil
	})
	view, e := siwcLogout(context.Background(), base, other.ID)
	if e != nil || calls != 1 || view["revoked"] != false || view["active"] != b.Active {
		t.Fatal("unconfirmed revocation misreported")
	}
	saved, err := siwcLoad(base)
	if err != nil || len(saved.Accounts) != 2 {
		t.Fatal(err)
	}
	if saved.Accounts[1].Tokens != (siwcSet{}) || saved.Accounts[1].Client != other.Client || saved.Accounts[0].Tokens != b.Accounts[0].Tokens {
		t.Fatal("wrong logout scope")
	}
	raw, _ := json.Marshal(view)
	for _, secret := range []string{"offline-access", "offline-refresh", "offline-identity", b.Accounts[0].Subject, b.Host, other.Client} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("sensitive field reached UI")
		}
	}
}

func TestPlanConfirmationRecheckAndNoPostReplay(t *testing.T) {
	siwcOffline(t)
	clearCatalog()
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old; clearCatalog() })
	base := t.TempDir()
	h, err := newHub(filepath.Join(base, "Papers"))
	if err != nil {
		t.Fatal(err)
	}
	b := syntheticBook()
	if err := b.save(base); err != nil {
		t.Fatal(err)
	}
	nGet, nPost := 0, 0
	model := "mock-model"
	mockStatus := 401
	http.DefaultTransport = planFakeTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer "+b.Accounts[0].Tokens.Access {
			t.Fatal("wrong profile")
		}
		switch r.URL.String() {
		case planModelEndpoint:
			nGet++
			if r.Body != nil && r.Body != http.NoBody {
				t.Fatal("catalog received a document")
			}
			return planReply(200, "application/json", `{"models":[{"slug":"`+model+`","visibility":"list"}]}`), nil
		case planInferenceEndpoint:
			nPost++
			return planReply(mockStatus, "application/json", `{"detail":"private-synthetic-paper offline-access-1"}`), nil
		default:
			t.Fatal("wrong destination")
			return nil, context.Canceled
		}
	})
	ctx := context.Background()
	query := Request{Action: "plan-models", Profile: b.Active}
	run := func(q Request) error { _, err := h.run(ctx, q); return err }
	if err := run(query); err != nil {
		t.Fatal(err)
	}
	q := Request{Action: "plan-read", Profile: b.Active, Prompt: "private-synthetic-paper", Model: model}
	if err := run(q); err == nil || nGet != 1 || nPost != 0 {
		t.Fatal("unconfirmed request sent")
	}
	q.Confirmed = true
	model = "changed"
	if err := run(q); err == nil || nGet != 2 || nPost != 0 {
		t.Fatal("stale model submitted")
	}
	model = q.Model
	for idx, status := range []int{401, 403, 429, 503} {
		mockStatus = status
		if err := run(query); err != nil {
			t.Fatal(err)
		}
		err := run(q)
		if err == nil || strings.Contains(err.Error(), q.Prompt) || strings.Contains(err.Error(), b.Accounts[0].Tokens.Access) || nPost != idx+1 {
			t.Fatal("error leaked or replayed")
		}
		if err := run(q); err == nil || nPost != idx+1 {
			t.Fatal("continued after failure")
		}
	}
}

func TestVaultPrivateFileAndIntegrity(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, vaultFile)
	other := filepath.Join(root, "other")
	if err := os.WriteFile(other, []byte("mock"), 0600); err != nil {
		t.Fatal(err)
	}
	checkReject := func() {
		t.Helper()
		if _, err := readVault(root); !errors.Is(err, errVault) {
			t.Fatal("unsafe read")
		}
		if err := writeVault(root, nil); !errors.Is(err, errVault) {
			t.Fatal("unsafe write")
		}
	}
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	checkReject()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(other, path); err != nil {
		t.Fatal(err)
	}
	checkReject()
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	checkReject()
	key := bytes.Repeat([]byte{9}, 32)
	sealed, err := sealRecord(key, []byte("test-data"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unsealRecord(make([]byte, 32), sealed); !errors.Is(err, errVault) {
		t.Fatal("wrong key accepted")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := unsealRecord(key, sealed); !errors.Is(err, errVault) {
		t.Fatal("invalid record accepted")
	}
}

func TestSIWCConcurrentRenewalAndNotBefore(t *testing.T) {
	siwcOffline(t)
	ctx := context.Background()
	root := t.TempDir()
	book := syntheticBook()
	book.Accounts[0].Tokens.Lifetime = 60
	book.Accounts[0].Tokens.Earliest = time.Now().Unix() + 30
	if err := book.save(root); err != nil {
		t.Fatal(err)
	}
	// Before earliest_refresh_at, a still-valid access token is used.
	if token, err := siwcAccess(ctx, root, book.Active, false); err != nil || token != book.Accounts[0].Tokens.Access {
		t.Fatal("renewed too early")
	}
	book.Accounts[0].Tokens.Saved -= 120
	book.Accounts[0].Tokens.Earliest = 0
	if err := book.save(root); err != nil {
		t.Fatal(err)
	}
	calls := 0
	siwcHTTP.Transport = siwcMock(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != siwcTokenURL || r.ParseForm() != nil || r.Form.Get("refresh_token") != book.Accounts[0].Tokens.Refresh || r.Form.Get("grant_type") != "refresh_token" {
			return nil, errors.New("unexpected renewal")
		}
		return planReply(200, "application/json", `{"access_token":"offline-access-2","refresh_token":"offline-refresh-2","expires_in":3600,"token_type":"Bearer","earliest_refresh_at":1234}`), nil
	})
	complete := make(chan bool, 8)
	for i := 0; i < cap(complete); i++ {
		go func() {
			v, e := siwcAccess(ctx, root, book.Active, false)
			complete <- e == nil && v == "offline-access-2"
		}()
	}
	for i := 0; i < cap(complete); i++ {
		if !<-complete {
			t.Error("unexpected concurrent refresh result")
		}
	}
	saved, err := siwcLoad(root)
	if calls != 1 || err != nil || len(saved.Accounts) != 1 || saved.Accounts[0].Tokens.Earliest != 1234 || !saved.Accounts[0].authorized() {
		t.Fatal("refresh did not atomically replace one credential set")
	}
}

func TestPlanDiagnosticPrivacy(t *testing.T) {
	const canary = "fictional_paper_sentence"
	m := responseMeta("responses", planReply(400, "application/json", ""))
	err := m.failure("error", planProblem{Code: canary, Param: canary})
	if strings.Contains(err.Error(), canary) || strings.Contains(err.Error(), "req_example") {
		t.Fatal("unrecognized fields or raw request identifier echoed")
	}
	m.status = 403
	err = m.failure("error", planProblem{Code: "chatpass_v2_scope_not_authorized", Param: "input[0].content"})
	for _, detail := range []string{"HTTP 403", "chatpass_v2_scope_not_authorized", "input[0].content", "ref="} {
		if !strings.Contains(err.Error(), detail) {
			t.Fatal("missing safe diagnostic")
		}
	}
}
