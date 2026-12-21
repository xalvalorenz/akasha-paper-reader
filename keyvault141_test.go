package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Inject just the parent reply, not the account handler. Exercise the real
// authenticated vault format, session gate, model checks and local store.
func fixtureVault141(t *testing.T, expired bool) (string, *Hub, []byte) {
	t.Helper()
	siwcOffline(t)
	base := t.TempDir()
	oldRequest, oldHTTP := requestVaultKey, http.DefaultTransport
	t.Cleanup(func() { requestVaultKey = oldRequest; http.DefaultTransport = oldHTTP; clearCatalog() })
	http.DefaultTransport = planFakeTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected upstream request")
		return nil, context.Canceled
	})
	siwcReadFile, siwcSaveFile = readVaultContext, writeVaultContext
	key := bytes.Repeat([]byte{0x42}, 32)
	b := syntheticBook()
	if expired {
		b.Accounts[0].Tokens.Saved -= 3700
	}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	boxed, err := sealRecord(key, raw)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(base, vaultFile), boxed, 0600); err != nil {
		t.Fatal(err)
	}
	requestVaultKey = func(bool) ([]byte, error) { t.Fatal("unexpected keychain lookup"); return nil, errKey }
	h, err := newHub(filepath.Join(base, "Papers"))
	if err != nil {
		t.Fatal(err)
	}
	return base, h, key
}

func TestVaultOffline141(t *testing.T) {
	base, h, _ := fixtureVault141(t, false)
	ctx := context.Background()
	if _, err := h.run(ctx, Request{Action: "settings", Engine: "plan", Model: "fixture"}); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 3; n++ {
		started, err := newHub(filepath.Join(base, "Papers"))
		if err != nil || started.cfg.Engine != "plan" {
			t.Fatal("saved plan setting was lost", err)
		}
		for _, req := range []Request{{Action: "init"}, {Action: "load", ID: "tensor"}, {Action: "references"}, {Action: "note", ID: "tensor", Note: "offline"}} {
			if _, err = started.run(ctx, req); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = started.run(ctx, Request{Action: "plan-read", Profile: "alpha", Prompt: "not confirmed"}); err == nil {
			t.Fatal("accepted unconfirmed request")
		}
	}
	// Calling the vault helper without an account operation cannot contact the parent.
	if _, err := readVaultContext(ctx, base); !errors.Is(err, errKey) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := h.run(canceled, Request{Action: "account-status", WithModels: true}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestVaultOutcomes141(t *testing.T) {
	for _, item := range []struct {
		reply    string
		expected error
	}{
		{"CANCELLED", errKeyCanceled}, {"DENIED", errKeyDenied}, {"LOCKED", errKeyLocked}, {"MISSING", errKeyMissing}, {"ERROR", errKey}, {"KEY fake-secret", errKey},
	} {
		t.Run(strings.Fields(item.reply)[0], func(t *testing.T) {
			base, h, _ := fixtureVault141(t, false)
			path := filepath.Join(base, vaultFile)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			requestVaultKey = func(create bool) ([]byte, error) {
				calls++
				if create {
					t.Fatal("attempt to replace existing vault")
				}
				return parseVaultReply(item.reply)
			}
			for i, q := range []Request{{Action: "account-status", WithModels: true}, {Action: "account-login", WithModels: true}, {Action: "account-logout", Profile: "alpha"}, {Action: "plan-models", Profile: "alpha"}, {Action: "plan-read", Profile: "alpha", Model: "mock", Confirmed: true, Prompt: "synthetic"}} {
				if q.Action == "plan-read" {
					modelBase, modelProfile = base, "alpha"
					visibleModels["mock"] = true
				}
				if _, err := h.run(context.Background(), q); !errors.Is(err, item.expected) || strings.Contains(userError(err), "fake-secret") {
					t.Fatal("wrong sanitized outcome", err)
				}
				if calls != i+1 {
					t.Fatal("more than one lookup per requested action")
				}
				if _, err = h.run(context.Background(), Request{Action: "init"}); err != nil || calls != i+1 {
					t.Fatal("implicit retry after rejection")
				}
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("vault changed on failure")
			}
			// A second attempt in one action cannot turn READ denial into CREATE.
			op := &vaultUse{base: base, request: requestVaultKey}
			defer op.close()
			ctx := context.WithValue(context.Background(), operationKey{}, op)
			for _, create := range []bool{false, true, false} {
				if _, e := operationSecret(ctx, base, create); e != item.expected {
					t.Fatal(e)
				}
			}
			if calls != 6 {
				t.Fatal("same-action retry")
			}
		})
	}
}

func TestVaultSingleUse141(t *testing.T) {
	base, h, key := fixtureVault141(t, true)
	ctx := context.Background()
	calls, refresh, catalog := 0, 0, 0
	var working []byte
	requestVaultKey = func(create bool) ([]byte, error) {
		if create {
			t.Fatal("did not find original item")
		}
		calls++
		var err error
		working, err = parseVaultReply("KEY " + base64.StdEncoding.EncodeToString(key))
		return working, err
	}
	siwcHTTP.Transport = siwcMock(func(r *http.Request) (*http.Response, error) {
		refresh++
		if r.URL.String() != siwcTokenURL {
			t.Fatal("unexpected token endpoint")
		}
		return planReply(200, "application/json", `{"access_token":"offline-2","refresh_token":"offline-refresh-2","expires_in":3600,"token_type":"Bearer"}`), nil
	})
	http.DefaultTransport = planFakeTransport(func(r *http.Request) (*http.Response, error) {
		catalog++
		if r.URL.String() != planModelEndpoint || r.Header.Get("Authorization") != "Bearer offline-2" || (r.Body != nil && r.Body != http.NoBody) {
			t.Fatal("unexpected material or endpoint")
		}
		return planReply(200, "application/json", `{"models":[{"slug":"mock","visibility":"list"}]}`), nil
	})
	verify := func(n int) {
		t.Helper()
		if calls != n || !bytes.Equal(working, make([]byte, 32)) {
			t.Fatal("working key was repeated or retained")
		}
	}
	if _, err := h.run(ctx, Request{Action: "account-status"}); err != nil {
		t.Fatal(err)
	}
	verify(1)
	if catalog != 0 || refresh != 0 {
		t.Fatal("network on local-only status")
	}
	view, err := h.run(ctx, Request{Action: "account-status", WithModels: true})
	if err != nil {
		t.Fatal(err)
	}
	verify(2)
	if catalog != 1 || refresh != 1 || len(view.(Map)["models"].([]Map)) != 1 {
		t.Fatalf("catalog=%d refresh=%d error=%v", catalog, refresh, view.(Map)["modelProblem"])
	}
	v, _ := json.Marshal(view)
	if bytes.Contains(v, []byte("offline-")) {
		t.Fatal("credential leak")
	}
	boxed, err := os.ReadFile(filepath.Join(base, vaultFile))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := unsealRecord(key, boxed)
	if err != nil || !bytes.Contains(plain, []byte("offline-refresh-2")) || bytes.Contains(boxed, []byte("offline-refresh-2")) {
		t.Fatal("rotated vault mismatch")
	}
	if _, err = h.run(ctx, Request{Action: "account-status"}); err != nil {
		t.Fatal(err)
	}
	verify(3)
}
