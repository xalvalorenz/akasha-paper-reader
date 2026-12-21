package main

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type siwcAttempt struct {
	state, nonce, verifier, redirect, client, code string
}

func (a siwcAttempt) authorize(host, hint string, consent bool) string {
	sum := sha256.Sum256([]byte(a.verifier))
	q := url.Values{
		"ext_agent_host_id": {host}, "scope": {siwcScopes}, "resource": {siwcResource}, "response_type": {"code"},
		"redirect_uri": {a.redirect}, "nonce": {a.nonce}, "state": {a.state},
		"code_challenge_method": {"S256"}, "code_challenge": {siwcB64.EncodeToString(sum[:])},
	}
	if a.client == "" {
		q.Set("client_id", siwcDynamic)
		q.Set("agent_name_hint", "虚空终端")
	} else {
		q.Set("client_id", a.client)
		if hint != "" {
			q.Set("id_token_hint", hint)
		}
		if consent {
			q.Set("prompt", "consent")
		}
	}
	return siwcAuthorize + "?" + q.Encode()
}

var siwcStateErr = errors.New("本机授权请求不匹配，已拒绝此回调，请返回正确的登录页面")

func (a *siwcAttempt) callback(q url.Values) error {
	if len(q["state"]) != 1 || a.state == "" || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(a.state)) != 1 {
		return siwcStateErr
	}
	if q.Has("iss") && (len(q["iss"]) != 1 || q.Get("iss") != siwcIssuer) {
		return errors.New("登录回调来源不匹配")
	}
	if q.Has("error") {
		if q.Get("error") == "access_denied" {
			return errors.New("你已拒绝本次授权。可继续手动精读，或稍后再次登录")
		}
		return errors.New("OpenAI 未完成此次授权，请检查所选账号和工作区权限")
	}
	if len(q["code"]) != 1 || strings.TrimSpace(q.Get("code")) == "" || strings.ContainsAny(q.Get("code"), " \r\n\t") || len(q["client_id"]) > 1 {
		return errors.New("登录回调缺少授权码或参数重复，请重新登录")
	}
	if a.client == "" {
		a.client = q.Get("client_id")
	} else if q.Has("client_id") && q.Get("client_id") != a.client {
		return errors.New("回调中的注册标识不匹配，已停止登录")
	}
	if strings.TrimSpace(a.client) == "" || strings.ContainsAny(a.client, " \r\n\t") || a.client == siwcDynamic || len(a.client) > 1024 {
		return errors.New("注册未完成，未取得有效的客户端标识")
	}
	a.code = q.Get("code")
	return nil
}

var siwcOpenBrowser = func(ctx context.Context, local string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("请在 Mac 应用中登录")
	}
	if exec.CommandContext(ctx, "/usr/bin/open", local).Run() != nil {
		return errors.New("无法打开系统浏览器，请检查默认浏览器后重试")
	}
	return nil
}

func siwcFlow(parent context.Context, host, client, hint string, consent bool) (siwcAttempt, error) {
	var empty siwcAttempt
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return empty, errors.New("无法启动本机授权回调，请检查端口权限")
	}
	defer l.Close()
	origin := "http://" + l.Addr().String()
	attempt := siwcAttempt{state: siwcOpaque(), nonce: siwcOpaque(), verifier: siwcOpaque(), client: client, redirect: origin + "/auth/callback"}
	// Pass only an unguessable local URL to open(1). The one-time redirect
	// keeps a returning user's ID token hint out of process arguments.
	path := "/begin/" + siwcOpaque()
	started := make(chan struct{}, 1)
	type event struct {
		result siwcAttempt
		err    error
	}
	finished := make(chan event, 1)
	consumed := make(chan struct{}, 1)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 32768, ErrorLog: log.New(io.Discard, "", 0)}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if r.Method != http.MethodGet || r.Host != l.Addr().String() || r.URL.IsAbs() || r.URL.EscapedPath() != r.URL.Path {
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case path:
			select {
			case started <- struct{}{}:
				w.Header().Set("Location", attempt.authorize(host, hint, consent))
				w.WriteHeader(http.StatusFound)
			default:
				w.WriteHeader(410)
			}
		case "/auth/callback":
			a := attempt
			q, e := url.ParseQuery(r.URL.RawQuery)
			if e != nil {
				http.Error(w, "无效的回调参数", 400)
				return
			}
			e = a.callback(q)
			if errors.Is(e, siwcStateErr) {
				http.Error(w, e.Error(), 400)
				return
			}
			select {
			case consumed <- struct{}{}:
				finished <- event{a, e}
				if e != nil {
					http.Error(w, e.Error(), 400)
					return
				}
				fmt.Fprint(w, "虚空终端已收到回调，请返回应用查看身份验证与套餐授权结果。可以关闭此页。")
			default:
				w.WriteHeader(410)
			}
		default:
			w.WriteHeader(404)
		}
	})
	stop := make(chan struct{})
	go func() { defer close(stop); _ = srv.Serve(l) }()
	defer srv.Close()
	if e := siwcOpenBrowser(ctx, origin+path); e != nil {
		return empty, e
	}
	select {
	case <-ctx.Done():
		return empty, errors.New("登录已取消或超时，请按需重新发起")
	case <-stop:
		return empty, errors.New("授权回调已停止，请重新登录")
	case v := <-finished:
		cleanup, done := context.WithTimeout(context.Background(), time.Second)
		defer done()
		_ = srv.Shutdown(cleanup)
		return v.result, v.err
	}
}

// OAuth endpoints are fixed to the official issuer. Never forward tokens
// through redirects or include raw redirects, bodies, or headers in errors.
func siwcTrustedEndpoint(endpoint string) bool {
	u, e := url.Parse(endpoint)
	return e == nil && u.Scheme == "https" && u.Host == "auth.openai.com" && u.User == nil && u.Fragment == "" && u.RawQuery == ""
}
func siwcRequest(ctx context.Context, endpoint string, form url.Values) (int, []byte, error) {
	if !siwcTrustedEndpoint(endpoint) {
		return 0, nil, errors.New("OpenAI 授权端点不匹配")
	}
	method := http.MethodGet
	var body io.Reader
	if form != nil {
		method = http.MethodPost
		body = strings.NewReader(form.Encode())
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, body)
	if e != nil {
		return 0, nil, siwcErrNetwork
	}
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, e := siwcHTTP.Do(req)
	if e != nil {
		return 0, nil, siwcErrNetwork
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return res.StatusCode, nil, siwcErrNetwork
	}
	return res.StatusCode, raw, nil
}
func siwcExchange(ctx context.Context, q url.Values) (siwcSet, string, error) {
	status, raw, e := siwcRequest(ctx, siwcTokenURL, q)
	if e != nil {
		return siwcSet{}, "", e
	}
	var token siwcSet
	if status != 200 {
		var v struct{ Error json.RawMessage }
		var code string
		if json.Unmarshal(raw, &v) == nil && json.Unmarshal(v.Error, &code) != nil {
			var x struct{ Code string }
			if json.Unmarshal(v.Error, &x) == nil {
				code = x.Code
			}
		}
		switch code {
		case "invalid_client":
			e = errors.New("OpenAI 拒绝了该注册标识，请检查客户端配置")
		case "invalid_grant":
			e = errors.New("授权已失效，请重新登录")
		default:
			e = fmt.Errorf("OpenAI 授权服务拒绝请求（HTTP %d），请稍后重试", status)
		}
		return token, code, e
	}
	if json.Unmarshal(raw, &token) != nil || token.Access == "" || !strings.EqualFold(token.Type, "Bearer") || token.Lifetime < 1 || token.Lifetime > 86400 || strings.ContainsAny(token.Access, " \r\n\t") {
		return siwcSet{}, "", errors.New("OpenAI 返回的授权数据不完整，请重新登录")
	}
	// Distinguish a missing refresh scope (grant retained) from an explicitly
	// empty scope (grant withdrawn). A successful refresh rotates its secret.
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || strings.ContainsAny(token.Refresh, " \r\n\t") {
		return siwcSet{}, "", errors.New("返回的授权数据无效，请重新登录")
	}
	_, token.scopeReturned = fields["scope"]
	token.Saved = time.Now().Unix()
	token.Earliest = 0
	if b := fields["earliest_refresh_at"]; b != nil {
		var t string
		if json.Unmarshal(b, &t) != nil {
			t = string(b)
		}
		if stamp, err := strconv.ParseInt(t, 10, 64); err == nil {
			token.Earliest = stamp
		} else if instant, err := time.Parse(time.RFC3339, t); err == nil {
			token.Earliest = instant.Unix()
		}
	}
	if q.Get("grant_type") == "authorization_code" && slices.Contains(strings.Fields(token.Scope), "offline_access") && token.Refresh == "" {
		return siwcSet{}, "", errors.New("未收到已授权的续期凭据，请重新登录")
	}
	return token, "", nil
}
func siwcRevoke(ctx context.Context, client, refresh string) bool {
	for i := 0; i < 3; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(time.Duration(1<<(i-1)) * time.Second):
			}
		}
		status, b, e := siwcRequest(ctx, siwcDiscovery, nil)
		if e != nil || status >= 500 {
			continue
		}
		var meta struct {
			Issuer string
			Revoke string `json:"revocation_endpoint"`
		}
		if status != 200 || json.Unmarshal(b, &meta) != nil || meta.Issuer != siwcIssuer || !siwcTrustedEndpoint(meta.Revoke) {
			return false
		}
		status, b, e = siwcRequest(ctx, meta.Revoke, url.Values{"token": {refresh}, "token_type_hint": {"refresh_token"}, "client_id": {client}})
		if e == nil && status < 500 {
			return status == 200 && strings.TrimSpace(string(b)) == ""
		}
	}
	return false
}

type siwcClaims struct {
	Subject         string          `json:"sub"`
	Email           string          `json:"email"`
	Issuer          string          `json:"iss"`
	Nonce           string          `json:"nonce"`
	Audience        json.RawMessage `json:"aud"`
	AuthorizedParty string          `json:"azp"`
	Issued          int64           `json:"iat"`
	Expiry          int64           `json:"exp"`
	NotBefore       int64           `json:"nbf"`
}

var siwcIdentityErr = errors.New("OpenAI 身份签名或声明验证未通过，请检查系统时间并重新登录")

func siwcVerify(ctx context.Context, compact, client, nonce string) (siwcClaims, error) {
	var empty siwcClaims
	parts := strings.Split(compact, ".")
	if len(parts) != 3 || client == "" || nonce == "" {
		return empty, siwcIdentityErr
	}
	header, e := siwcB64.DecodeString(parts[0])
	if e != nil {
		return empty, siwcIdentityErr
	}
	var h struct {
		Alg, Kid string
		Crit     []string
	}
	if json.Unmarshal(header, &h) != nil || h.Alg != "RS256" || h.Kid == "" || len(h.Crit) != 0 {
		return empty, siwcIdentityErr
	}
	signature, e := siwcB64.DecodeString(parts[2])
	if e != nil {
		return empty, siwcIdentityErr
	}
	status, raw, e := siwcRequest(ctx, siwcJWKS, nil)
	if e != nil {
		return empty, e
	}
	var keys struct {
		Keys []struct{ Kty, Kid, Alg, Use, N, E string }
	}
	if status != 200 || json.Unmarshal(raw, &keys) != nil {
		return empty, errors.New("无法取得 OpenAI 签名验证公钥，请稍后重新登录")
	}
	var key *rsa.PublicKey
	for _, k := range keys.Keys {
		if k.Kid != h.Kid {
			continue
		}
		if key != nil || k.Kty != "RSA" || (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != "RS256") {
			return empty, siwcIdentityErr
		}
		n, ne := siwcB64.DecodeString(k.N)
		ex, ee := siwcB64.DecodeString(k.E)
		if ne != nil || ee != nil || len(n) > 1024 || len(ex) > 4 {
			return empty, siwcIdentityErr
		}
		key = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(ex).Int64())}
		if key.N.BitLen() < 2048 || key.E < 3 || key.E%2 != 1 {
			return empty, siwcIdentityErr
		}
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if key == nil || rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) != nil {
		return empty, siwcIdentityErr
	}
	payload, e := siwcB64.DecodeString(parts[1])
	if e != nil {
		return empty, siwcIdentityErr
	}
	var claims siwcClaims
	if json.Unmarshal(payload, &claims) != nil {
		return empty, siwcIdentityErr
	}
	var aud []string
	var single string
	if json.Unmarshal(claims.Audience, &single) == nil {
		aud = []string{single}
	} else if json.Unmarshal(claims.Audience, &aud) != nil {
		return empty, siwcIdentityErr
	}
	now := time.Now().Unix()
	if claims.Issuer != siwcIssuer || claims.Subject == "" || claims.Expiry <= now || claims.Issued <= 0 || claims.Issued > now+5 || claims.Issued >= claims.Expiry || claims.NotBefore > now+5 ||
		!slices.Contains(aud, client) || ((len(aud) > 1 || claims.AuthorizedParty != "") && claims.AuthorizedParty != client) ||
		subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(nonce)) != 1 {
		return empty, siwcIdentityErr
	}
	return claims, nil
}
