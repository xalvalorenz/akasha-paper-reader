package main

// Sign in with ChatGPT for personal local installations. Never reuse the
// ChatGPT desktop app's session. Tokens are only used by the native service.
// https://developers.openai.com/siwc/token-sharing-open-source/sign-in
// https://developers.openai.com/siwc/token-sharing-open-source/profiles-and-sessions
import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	siwcIssuer     = "https://auth.openai.com"
	siwcResource   = "https://api.openai.com/v1"
	siwcAuthorize  = siwcIssuer + "/api/accounts/authorize"
	siwcTokenURL   = siwcIssuer + "/api/accounts/oauth/token"
	siwcDiscovery  = siwcIssuer + "/.well-known/openid-configuration"
	siwcJWKS       = siwcIssuer + "/.well-known/jwks.json"
	siwcDynamic    = "dynamic_agent_client"
	siwcPermission = "chatgpt.tokens.use.direct"
	siwcScopes     = "openid profile email offline_access resource.invoke " + siwcPermission
)

var siwcGate sync.Mutex // the application also holds a per-library process lock
var siwcLoginGate sync.Mutex

// Production has no plaintext credential store. Darwin replaces these
// functions at init with the Keychain-backed store in keyvault.go.
var siwcReadFile = func(context.Context, string) ([]byte, error) { return nil, os.ErrNotExist }
var siwcSaveFile = func(context.Context, string, []byte) error {
	return errors.New("请通过虚空终端 Mac 应用使用账号功能")
}
var siwcB64 = base64.RawURLEncoding
var siwcHostPattern = regexp.MustCompile(`^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
var siwcErrStore = errors.New("无法安全读取或更新本机授权记录，请检查钥匙串、磁盘空间与文件权限")
var siwcErrLogin = errors.New("该账号的授权不可用，请在设置中重新登录 ChatGPT")
var siwcErrScope = errors.New("已验证账号身份，但未获 ChatGPT 套餐使用权限。请重新授权或使用手动精读")
var siwcErrNetwork = errors.New("无法访问 OpenAI 授权服务，请检查网络后重试")
var siwcHTTP = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type siwcSet struct {
	Access        string `json:"access_token"`
	Refresh       string `json:"refresh_token"`
	Identity      string `json:"id_token"`
	Type          string `json:"token_type"`
	Scope         string `json:"scope"`
	Lifetime      int64  `json:"expires_in"`
	Saved         int64  `json:"saved_at"`
	Earliest      int64  `json:"refresh_after,omitempty"`
	scopeReturned bool   // Only used while processing a new response.
}
type siwcProfile struct {
	ID, Client, Subject, Email string
	Tokens                     siwcSet
	Welcomed                   bool
}
type siwcBook struct {
	Host, Active string
	Accounts     []siwcProfile
	Welcomed     bool
}

func siwcOpaque() string { b := make([]byte, 32); rand.Read(b); return siwcB64.EncodeToString(b) }
func siwcNewHost() string {
	var u [16]byte
	rand.Read(u[:])
	u[6] = (u[6] & 15) | 64
	u[8] = (u[8] & 63) | 128
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", u[:4], u[4:6], u[6:8], u[8:10], u[10:])
}
func (p *siwcProfile) signedIn() bool {
	if p == nil || p.Tokens.Access == "" {
		return false
	}
	age := time.Now().Unix() - p.Tokens.Saved
	return age >= -5 && (age < p.Tokens.Lifetime || (p.Tokens.Refresh != "" && age < 30*24*60*60))
}
func (p *siwcProfile) authorized() bool {
	return p.signedIn() && slices.Contains(strings.Fields(p.Tokens.Scope), siwcPermission)
}
func (b *siwcBook) profile(id string) *siwcProfile {
	for i := range b.Accounts {
		if b.Accounts[i].ID == id {
			return &b.Accounts[i]
		}
	}
	return nil
}
func (b *siwcBook) view() Map {
	accounts := []Map{}
	for i, p := range b.Accounts {
		label := p.Email
		if label == "" {
			label = "ChatGPT"
		}
		accounts = append(accounts, Map{"id": p.ID, "label": fmt.Sprintf("%s · #%d", label, i+1), "authorized": p.authorized(), "signedIn": p.signedIn(), "hasCredentials": p.Tokens.Access != "" || p.Tokens.Refresh != "" || p.Tokens.Identity != ""})
	}
	return Map{"active": b.Active, "accounts": accounts}
}
func siwcLoadContext(ctx context.Context, base string) (b siwcBook, err error) {
	data, e := siwcReadFile(ctx, base)
	if errors.Is(e, os.ErrNotExist) {
		return b, nil
	}
	if e != nil {
		return b, e
	}
	defer clear(data)
	if json.Unmarshal(data, &b) != nil || !siwcHostPattern.MatchString(b.Host) {
		return b, siwcErrStore
	}
	ids, clients := map[string]bool{}, map[string]bool{}
	for _, p := range b.Accounts {
		if p.ID == "" || p.Subject == "" || p.Client == "" || p.Client == siwcDynamic || ids[p.ID] || clients[p.Client] {
			return b, siwcErrStore
		}
		ids[p.ID] = true
		clients[p.Client] = true
	}
	if b.Active != "" && !ids[b.Active] {
		return b, siwcErrStore
	}
	// v1.2 recorded one welcome flag per installation. Preserve it for
	// existing authorized accounts, and welcome newly added users separately.
	if b.Welcomed {
		for i := range b.Accounts {
			if b.Accounts[i].authorized() {
				b.Accounts[i].Welcomed = true
			}
		}
		b.Welcomed = false
	}
	return b, nil
}
func (b *siwcBook) saveContext(ctx context.Context, base string) error {
	data, e := json.Marshal(b)
	if e != nil || len(data) > 8<<20 {
		return siwcErrStore
	}
	defer clear(data)
	return siwcSaveFile(ctx, base, data)
}
func siwcStatus(ctx context.Context, base string) (Map, error) {
	siwcGate.Lock()
	defer siwcGate.Unlock()
	b, e := siwcLoadContext(ctx, base)
	if e != nil {
		return nil, e
	}
	return b.view(), nil
}
func siwcLogin(ctx context.Context, base, profile string) (Map, error) {
	if !siwcLoginGate.TryLock() {
		return nil, errors.New("已有登录在进行中，请先完成或取消该次授权")
	}
	defer siwcLoginGate.Unlock()
	siwcGate.Lock()
	b, e := siwcLoadContext(ctx, base)
	if e == nil && profile != "" && b.profile(profile) == nil {
		e = siwcErrLogin
	}
	if e == nil && b.Host == "" {
		b.Host = siwcNewHost()
		e = b.saveContext(ctx, base)
	}
	siwcGate.Unlock()
	if e != nil {
		return nil, e
	}
	client, subject, hint := "", "", ""
	consent := false
	if profile != "" {
		current := b.profile(profile)
		if current == nil {
			return nil, siwcErrLogin
		}
		client, subject, hint = current.Client, current.Subject, current.Tokens.Identity
		consent = current.signedIn() && !current.authorized()
	}
	for attempt := 0; attempt < 2; attempt++ {
		result, err := siwcFlow(ctx, b.Host, client, hint, consent)
		if err != nil {
			return nil, err
		}
		client = result.client
		token, code, err := siwcExchange(ctx, url.Values{"grant_type": {"authorization_code"}, "client_id": {client}, "code": {result.code}, "code_verifier": {result.verifier}, "redirect_uri": {result.redirect}, "resource": {siwcResource}})
		if err != nil {
			if attempt == 0 && code == "invalid_grant" && ctx.Err() == nil {
				continue
			}
			return nil, err
		}
		identity, err := siwcVerify(ctx, token.Identity, client, result.nonce)
		if err != nil {
			return nil, err
		}
		if subject != "" && identity.Subject != subject {
			return nil, errors.New("身份与所选注册记录不匹配，已有授权未被替换")
		}
		siwcGate.Lock()
		defer siwcGate.Unlock()
		updated, err := siwcLoadContext(ctx, base)
		if err != nil {
			return nil, err
		}
		if updated.Host != b.Host || ctx.Err() != nil {
			return nil, errors.New("此次登录已取消，或本机授权记录发生变更")
		}
		var target *siwcProfile
		if profile != "" {
			target = updated.profile(profile)
			if target == nil || target.Client != client || target.Subject != identity.Subject {
				return nil, siwcErrStore
			}
		} else {
			for _, p := range updated.Accounts {
				if p.Client == client {
					return nil, errors.New("该注册记录已存在，请从已保存账号中选择后重新授权")
				}
			}
			updated.Accounts = append(updated.Accounts, siwcProfile{ID: siwcOpaque(), Client: client, Subject: identity.Subject})
			target = &updated.Accounts[len(updated.Accounts)-1]
		}
		target.Email = identity.Email
		target.Tokens = token
		updated.Active = target.ID
		first := !target.Welcomed && target.authorized()
		if first {
			target.Welcomed = true
		}
		if err = updated.saveContext(ctx, base); err != nil {
			return nil, err
		}
		status := updated.view()
		status["first"] = first
		return status, nil
	}
	return nil, siwcErrLogin
}
func siwcAccess(ctx context.Context, base, profile string, forceRefresh bool) (string, error) {
	siwcGate.Lock()
	defer siwcGate.Unlock()
	b, e := siwcLoadContext(ctx, base)
	if e != nil {
		return "", e
	}
	p := b.profile(profile)
	if profile == "" || b.Active != profile || !p.signedIn() {
		return "", siwcErrLogin
	}
	if !p.authorized() {
		return "", siwcErrScope
	}
	old := p.Tokens
	now := time.Now().Unix()
	if !forceRefresh && (old.Saved+old.Lifetime > now+90 || old.Refresh == "" || now < old.Earliest) {
		if old.Saved+old.Lifetime <= now {
			return "", siwcErrLogin
		}
		return old.Access, nil
	}
	if old.Refresh == "" {
		return "", siwcErrLogin
	}
	token, code, e := siwcExchange(ctx, url.Values{"grant_type": {"refresh_token"}, "client_id": {p.Client}, "refresh_token": {old.Refresh}, "resource": {siwcResource}})
	if e != nil {
		switch code {
		case "invalid_grant", "invalid_refresh_token", "token_expired", "refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused":
			p.Tokens = siwcSet{}
			if saveErr := b.saveContext(ctx, base); saveErr != nil {
				return "", saveErr
			}
			return "", siwcErrLogin
		}
		return "", e
	}
	// Refresh binds to the original grant. Keep only the original validated
	// ID token for hints. It is not used to establish a fresh user identity.
	token.Identity = old.Identity
	if !token.scopeReturned {
		token.Scope = old.Scope
	}
	if token.Refresh == "" || token.Refresh == old.Refresh {
		// Never re-use a spent rotating grant after an incomplete HTTP 200.
		p.Tokens = siwcSet{}
		if e = b.saveContext(ctx, base); e != nil {
			return "", e
		}
		return "", errors.New("续期未返回新的续期凭据，已停止请求，请重新登录")
	}
	p.Tokens = token
	if e = b.saveContext(ctx, base); e != nil {
		return "", e
	}
	if !p.authorized() {
		return "", siwcErrScope
	}
	return token.Access, nil
}
func siwcLogout(ctx context.Context, base, profile string) (Map, error) {
	if !siwcLoginGate.TryLock() {
		return nil, errors.New("请先取消正在进行的登录")
	}
	defer siwcLoginGate.Unlock()
	siwcGate.Lock()
	defer siwcGate.Unlock()
	b, e := siwcLoadContext(ctx, base)
	if e != nil {
		return nil, e
	}
	p := b.profile(profile)
	if p == nil {
		return nil, siwcErrLogin
	}
	timeout, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	revoked := p.Tokens.Refresh != "" && siwcRevoke(timeout, p.Client, p.Tokens.Refresh)
	p.Tokens = siwcSet{}
	if b.Active == profile {
		b.Active = ""
	}
	if e = b.saveContext(ctx, base); e != nil {
		return nil, e
	}
	result := b.view()
	result["revoked"] = revoked
	return result, nil
}
