package main

// All sign-in traffic in this test is synthetic. The test browser accesses
// only the loopback listener. It never follows the redirect to OpenAI.
import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type siwcMock func(*http.Request) (*http.Response, error)

func (m siwcMock) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func siwcOffline(t *testing.T) {
	t.Helper()
	read, save, browser, httpClient := siwcReadFile, siwcSaveFile, siwcOpenBrowser, siwcHTTP
	siwcReadFile, siwcSaveFile = siwcDiskRead, siwcDiskSave
	siwcOpenBrowser = func(context.Context, string) error { t.Fatal("no real browser"); return context.Canceled }
	siwcHTTP = &http.Client{Transport: siwcMock(func(*http.Request) (*http.Response, error) {
		t.Fatal("no real endpoints")
		return nil, context.Canceled
	})}
	t.Cleanup(func() { siwcReadFile, siwcSaveFile, siwcOpenBrowser, siwcHTTP = read, save, browser, httpClient })
}
func TestSIWCStrictCallback(t *testing.T) {
	for _, c := range []struct {
		query, selected string
		valid           bool
	}{
		{"state=b&code=1&client_id=issued", "", false},
		{"state=a&state=a&code=1&client_id=issued", "", false},
		{"state=a&code=1&error=access_denied&client_id=issued", "", false},
		{"state=a&code=1&client_id=dynamic_agent_client", "", false},
		{"state=a&code=1", "", false},
		{"state=a&code=1&client_id=issued", "", true},
		{"state=a&code=1&client_id=other", "issued", false},
		{"state=a&code=1&client_id=issued&iss=https%3A%2F%2Fexample.invalid", "issued", false},
		{"state=a&code=1&client_id=issued&iss=https%3A%2F%2Fauth.openai.com", "issued", true},
		{"state=a&code=1&code=2&client_id=issued", "", false},
		{"state=a&code=1&client_id=issued&client_id=issued", "", false},
		{"state=a&code=1", "issued", true},
	} {
		a := siwcAttempt{state: "a", client: c.selected}
		q, _ := url.ParseQuery(c.query)
		if e := a.callback(q); (e == nil) != c.valid || c.valid && a.client != "issued" {
			t.Errorf("%s: %v", c.query, e)
		}
	}
}
func TestSIWCOfflineSignInAndRotate(t *testing.T) {
	siwcOffline(t)
	base := t.TempDir()
	ctx := context.Background()
	if s, e := siwcStatus(ctx, base); e != nil || s["active"] != "" {
		t.Fatal(e)
	}
	if entries, _ := os.ReadDir(base); len(entries) > 0 {
		t.Fatal("checking status wrote local data")
	}
	// Standalone fixture for standards-based signature verification.
	testKey, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	var auth url.Values
	var host, previousState, previousNonce string
	consent := false
	useIDHint := false
	expectingNew := true
	subject, client := "sample-user", "sample-client"
	siwcOpenBrowser = func(ctx context.Context, local string) error {
		if !strings.HasPrefix(local, "http://127.0.0.1:") || !strings.Contains(local, "/begin/") || strings.Contains(local, "?") {
			t.Fatal("unexpected browser URL")
		}
		browser := &http.Client{Timeout: time.Second * 2, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		get := func(path string, expected int) *http.Response {
			response, e := browser.Get(path)
			if e != nil {
				t.Fatal(e)
			}
			response.Body.Close()
			if response.StatusCode != expected {
				t.Fatal(response.StatusCode)
			}
			return response
		}
		response := get(local, 302)
		get(local, 410)
		authURL, e := response.Location()
		if e != nil || !strings.HasPrefix(authURL.String(), siwcAuthorize+"?") {
			t.Fatal("unexpected authorize URL")
		}
		auth = authURL.Query()
		if auth.Get("resource") != siwcResource || auth.Get("scope") != siwcScopes || auth.Get("code_challenge_method") != "S256" || auth.Get("response_type") != "code" {
			t.Fatal("authorization parameters incomplete")
		}
		if host == "" {
			host = auth.Get("ext_agent_host_id")
		}
		if !siwcHostPattern.MatchString(host) || auth.Get("ext_agent_host_id") != host {
			t.Fatal("unstable host")
		}
		if previousState == auth.Get("state") || previousNonce == auth.Get("nonce") {
			t.Fatal("must use fresh nonce and state")
		}
		previousState, previousNonce = auth.Get("state"), auth.Get("nonce")
		callback := auth.Get("redirect_uri")
		if callback != strings.Split(local, "/begin/")[0]+"/auth/callback" {
			t.Fatal("incorrect callback")
		}
		get(callback+"?state=unrelated&code=fake", 400)
		q := url.Values{"code": {"example"}, "state": {previousState}}
		if expectingNew {
			if auth.Get("client_id") != siwcDynamic || auth.Get("agent_name_hint") != "虚空终端" {
				t.Fatal("initial registration")
			}
			q.Set("client_id", client)
		} else if auth.Get("client_id") != client || auth.Has("agent_name_hint") || auth.Has("id_token_hint") != useIDHint || (auth.Get("prompt") == "consent") != consent {
			t.Fatal("incorrect reauthorization")
		}
		get(callback+"?"+q.Encode(), 200)
		return nil
	}
	scope := siwcScopes
	invalid, networkFail, wrongNonce, badSignature, expired := false, false, false, false, false
	var refreshCount int
	siwcHTTP.Transport = siwcMock(func(r *http.Request) (*http.Response, error) {
		result := func(code int, v any) (*http.Response, error) {
			b, _ := json.Marshal(v)
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(string(b))), Header: http.Header{}, Request: r}, nil
		}
		switch r.URL.String() {
		case siwcTokenURL:
			if r.ParseForm() != nil || r.Form.Get("client_id") != client || r.Form.Get("resource") != siwcResource || r.Form.Has("client_secret") {
				t.Fatal("exchange fields")
			}
			if r.Form.Get("grant_type") == "refresh_token" {
				if r.Form.Has("scope") || r.Form.Get("refresh_token") == "" {
					t.Fatal("incorrect refresh")
				}
				if networkFail {
					return result(503, Map{"error": "temporary"})
				}
				if invalid {
					return result(400, Map{"error": Map{"code": "refresh_token_invalidated"}})
				}
				refreshCount++
				return result(200, Map{"access_token": "access-changed", "refresh_token": "refresh-changed", "expires_in": 3600, "token_type": "bearer"})
			}
			x := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if r.Form.Get("code") != "example" || r.Form.Get("redirect_uri") != auth.Get("redirect_uri") || siwcB64.EncodeToString(x[:]) != auth.Get("code_challenge") {
				t.Fatal("wrong PKCE or callback")
			}
			nonce := auth.Get("nonce")
			if wrongNonce {
				nonce = "wrong"
			}
			now := time.Now().Unix()
			expiry := now + 3600
			if expired {
				expiry = now - 1
			}
			header, _ := json.Marshal(Map{"alg": "RS256", "kid": "fixture"})
			payload, _ := json.Marshal(Map{"iss": siwcIssuer, "aud": client, "iat": now - 10, "exp": expiry, "sub": subject, "email": "example@example.invalid", "nonce": nonce})
			body := siwcB64.EncodeToString(header) + "." + siwcB64.EncodeToString(payload)
			digest := sha256.Sum256([]byte(body))
			sig, e := rsa.SignPKCS1v15(rand.Reader, testKey, crypto.SHA256, digest[:])
			if e != nil {
				t.Fatal(e)
			}
			if badSignature {
				sig[0] ^= 1
			}
			return result(200, Map{"access_token": "test-access", "refresh_token": "test-refresh", "token_type": "Bearer", "expires_in": 3600, "scope": scope, "id_token": body + "." + siwcB64.EncodeToString(sig)})
		case siwcJWKS:
			return result(200, Map{"keys": []Map{{"kid": "fixture", "kty": "RSA", "use": "sig", "alg": "RS256", "n": siwcB64.EncodeToString(testKey.N.Bytes()), "e": siwcB64.EncodeToString(big.NewInt(int64(testKey.E)).Bytes())}}})
		case siwcDiscovery:
			return result(200, Map{"issuer": siwcIssuer, "revocation_endpoint": siwcIssuer + "/test-revoke"})
		case siwcIssuer + "/test-revoke":
			if r.ParseForm() != nil || r.Form.Get("token") != "refresh-changed" || r.Form.Get("token_type_hint") != "refresh_token" || r.Form.Get("client_id") != client {
				t.Fatal("revocation")
			}
			return planReply(200, "text/plain", ""), nil
		}
		t.Fatal("unexpected network call")
		return nil, context.Canceled
	})
	for _, flag := range []*bool{&wrongNonce, &expired, &badSignature} {
		*flag = true
		if _, e := siwcLogin(ctx, base, ""); e == nil {
			t.Fatal("unverified sign-in")
		}
		*flag = false
	}
	scope = "openid profile email offline_access resource.invoke"
	status, e := siwcLogin(ctx, base, "")
	if e != nil {
		t.Fatal(e)
	}
	profile := status["active"].(string)
	if _, e := siwcAccess(ctx, base, profile, false); e != siwcErrScope {
		t.Fatal("scope not enforced", e)
	}
	expectingNew, consent, useIDHint = false, true, true
	scope = siwcScopes
	status, e = siwcLogin(ctx, base, profile)
	if e != nil || status["first"] != true {
		t.Fatal(e)
	}
	redacted, _ := json.Marshal(status)
	for _, secret := range []string{"test-access", "test-refresh", subject, client, host, "id_token"} {
		if strings.Contains(string(redacted), secret) {
			t.Fatal("secret in status")
		}
	}
	if info, e := os.Stat(filepath.Join(base, "Account", "profiles.json")); e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("file mode")
	}
	consent = false
	subject = "other"
	if _, e := siwcLogin(ctx, base, profile); e == nil {
		t.Fatal("wrong subject")
	}
	subject = "sample-user"
	if access, e := siwcAccess(ctx, base, profile, false); e != nil || access != "test-access" {
		t.Fatal(e)
	}
	networkFail = true
	if _, e := siwcAccess(ctx, base, profile, true); e == nil {
		t.Fatal("expected outage")
	}
	networkFail = false
	if access, e := siwcAccess(ctx, base, profile, true); e != nil || access != "access-changed" || refreshCount != 1 {
		t.Fatal(e)
	}
	status, e = siwcLogout(ctx, base, profile)
	if e != nil || status["revoked"] != true || status["active"] != "" {
		t.Fatal(e)
	}
	if _, e := siwcAccess(ctx, base, profile, false); e == nil {
		t.Fatal("active after logout")
	}
	useIDHint = false
	if status, e = siwcLogin(ctx, base, profile); e != nil || status["first"] != false {
		t.Fatal(e)
	}
	invalid = true
	if _, e = siwcAccess(ctx, base, profile, true); e != siwcErrLogin {
		t.Fatal("refresh failure")
	}
	if _, e = siwcAccess(ctx, base, profile, false); e == nil {
		t.Fatal("terminal refresh failure ignored")
	}
	expectingNew = true
	client = "sample-client-B"
	status, e = siwcLogin(ctx, base, "")
	if e != nil || len(status["accounts"].([]Map)) != 2 || status["active"] == profile || status["first"] != true {
		t.Fatal("separate registrations", e)
	}
	if _, e = siwcAccess(ctx, base, profile, false); e == nil {
		t.Fatal("used inactive profile")
	}
}

// Tests use a disposable directory on all platforms to avoid Keychain prompts.
func siwcDiskPath(base string, create bool) (string, error) {
	dir := filepath.Join(base, "Account")
	if create {
		if e := os.Mkdir(dir, 0700); e != nil && !errors.Is(e, fs.ErrExist) {
			return "", e
		}
	}
	st, e := os.Lstat(dir)
	if e != nil {
		return "", e
	}
	if !st.IsDir() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return "", siwcErrStore
	}
	return filepath.Join(dir, "profiles.json"), nil
}
func siwcDiskRead(_ context.Context, base string) ([]byte, error) {
	path, e := siwcDiskPath(base, false)
	if e != nil {
		return nil, e
	}
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 8<<20 {
		return nil, siwcErrStore
	}
	if s := st.Sys().(*syscall.Stat_t); s.Nlink != 1 || s.Uid != uint32(os.Getuid()) {
		return nil, siwcErrStore
	}
	return io.ReadAll(io.LimitReader(f, 8<<20))
}
func siwcDiskSave(_ context.Context, base string, b []byte) error {
	path, e := siwcDiskPath(base, true)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".new-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}

// Tests using the isolated mock disk store need no native operation.
func siwcLoad(base string) (siwcBook, error) { return siwcLoadContext(context.Background(), base) }
func (b *siwcBook) save(base string) error   { return b.saveContext(context.Background(), base) }
func readVault(base string) ([]byte, error)  { return readVaultContext(context.Background(), base) }
func writeVault(base string, raw []byte) error {
	return writeVaultContext(context.Background(), base, raw)
}
