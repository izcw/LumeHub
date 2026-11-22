package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"lumehub/internal/config"
	"lumehub/internal/model"
)

var errInvalidIdentity = errors.New("invalid DuoYu identity")

const flowTTL = 5 * time.Minute

type duoYuFlow struct {
	binding, nonce, verifier, returnTo string
	expires                            time.Time
}

type duoYuLogin struct {
	providerMu sync.Mutex
	provider   *oidc.Provider
	mu         sync.Mutex
	flows      map[string]duoYuFlow
}

// Only the gallery SPA can be a post-login destination.
func galleryReturnURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err == nil && strings.HasPrefix(raw, "/") && len(raw) <= 4096 && !u.IsAbs() && u.Host == "" &&
		!strings.ContainsAny(u.Path, "\\\r\n") && path.Clean(u.Path) == u.Path &&
		(u.Path == "/" || strings.HasPrefix(u.Path, "/gallery/") || strings.HasPrefix(u.Path, "/c/")) {
		return u
	}
	return &url.URL{Path: "/"}
}

func (d *duoYuLogin) discover(ctx context.Context, issuer string) (*oidc.Provider, error) {
	d.providerMu.Lock()
	defer d.providerMu.Unlock()
	if d.provider == nil {
		p, err := oidc.NewProvider(ctx, issuer)
		if err != nil {
			return nil, err
		}
		d.provider = p
	}
	return d.provider, nil
}

func oauthConfig(c config.DuoYu, p *oidc.Provider) oauth2.Config {
	ep := p.Endpoint()
	ep.AuthStyle = oauth2.AuthStyleInHeader
	scopes := []string{oidc.ScopeOpenID, "profile", "email"}
	if c.RefreshEnabled {
		scopes = append(scopes, oidc.ScopeOfflineAccess)
	}
	return oauth2.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, Endpoint: ep,
		RedirectURL: c.RedirectURL, Scopes: scopes}
}

func (d *duoYuLogin) remember(state string, f duoYuFlow) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for key, flow := range d.flows {
		if !time.Now().Before(flow.expires) {
			delete(d.flows, key)
		}
	}
	if len(d.flows) >= 4096 {
		return false
	}
	d.flows[state] = f
	return true
}

func (d *duoYuLogin) consume(state, binding string) (duoYuFlow, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f, ok := d.flows[state]
	if !ok || binding != f.binding {
		return duoYuFlow{}, false
	}
	delete(d.flows, state)
	return f, time.Now().Before(f.expires)
}

func (h *Handler) flowCookie(w http.ResponseWriter, state, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: "lumehub_oidc_" + state, Value: value, Path: config.DuoYuCallback,
		HttpOnly: true, Secure: h.auth.SecureCookies(), SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

func (h *Handler) startDuoYu(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	c := h.auth.DuoYu
	if !c.Ready() {
		http.Error(w, "多鱼登录配置不完整，请联系站点管理员", http.StatusServiceUnavailable)
		return
	}
	redirect, _ := url.Parse(c.RedirectURL)
	if origin := r.Header.Get("Origin"); origin != "" && origin != redirect.Scheme+"://"+redirect.Host {
		http.Error(w, "登录入口与回调地址不同源，请使用已登记的站点地址", http.StatusForbidden)
		return
	}
	var input struct {
		ReturnTo string `json:"returnTo"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&input); err != nil {
		http.Error(w, "无效的登录请求", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	p, err := h.duoyu.discover(ctx, c.Issuer)
	if err != nil {
		http.Error(w, "暂时无法连接多鱼账号中心，请稍后重试", http.StatusServiceUnavailable)
		return
	}
	state := oauth2.GenerateVerifier()
	f := duoYuFlow{binding: oauth2.GenerateVerifier(), nonce: oauth2.GenerateVerifier(), verifier: oauth2.GenerateVerifier(),
		returnTo: galleryReturnURL(input.ReturnTo).String(), expires: time.Now().Add(flowTTL)}
	if !h.duoyu.remember(state, f) {
		http.Error(w, "登录请求过多，请稍后重试", http.StatusTooManyRequests)
		return
	}
	h.flowCookie(w, state, f.binding, int(flowTTL.Seconds()))
	conf := oauthConfig(c, p)
	w.Header().Set("Content-Type", "application/json")
	options := []oauth2.AuthCodeOption{oidc.Nonce(f.nonce), oauth2.S256ChallengeOption(f.verifier)}
	if c.RefreshEnabled {
		options = append(options, oauth2.SetAuthURLParam("prompt", "consent"))
	}
	json.NewEncoder(w).Encode(map[string]string{"url": conf.AuthCodeURL(state, options...)})
}

func loginFailed(w http.ResponseWriter, r *http.Request, returnTo, reason string) {
	u := galleryReturnURL(returnTo)
	q := u.Query()
	q.Set("duoyu_login", reason)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusSeeOther)
}

func (h *Handler) finishDuoYu(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	q := r.URL.Query()
	state := q.Get("state")
	cookie, err := r.Cookie("lumehub_oidc_" + state)
	if err != nil {
		loginFailed(w, r, "/", "expired")
		return
	}
	f, ok := h.duoyu.consume(state, cookie.Value)
	if !ok {
		loginFailed(w, r, "/", "expired")
		return
	}
	h.flowCookie(w, state, "", -1)
	if q.Get("error") != "" || q.Get("code") == "" {
		loginFailed(w, r, f.returnTo, "incomplete")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	user, session, err := h.exchangeDuoYu(ctx, q.Get("code"), f)
	if err != nil {
		loginFailed(w, r, f.returnTo, "failed")
		return
	}
	h.auth.Invalidate(h.auth.TokenFromRequest(r))
	token, expires := h.auth.CreateDuoYuSession(user, session.deadline, session.check)
	h.auth.SetSessionCookie(w, token, expires)
	http.Redirect(w, r, f.returnTo, http.StatusSeeOther)
}

// Only the server-side session owns these tokens. Its lock serializes rotation and profile reads.
type duoYuCredentials struct {
	provider               *oidc.Provider
	client                 oauth2.Config
	token                  *oauth2.Token
	issuer, subject, nonce string
	deadline               time.Time
}

func (h *Handler) exchangeDuoYu(ctx context.Context, code string, f duoYuFlow) (*model.Account, *duoYuCredentials, error) {
	c := h.auth.DuoYu
	p, err := h.duoyu.discover(ctx, c.Issuer)
	if err != nil {
		return nil, nil, err
	}
	s := &duoYuCredentials{provider: p, client: oauthConfig(c, p), issuer: c.Issuer, nonce: f.nonce}
	t, err := s.client.Exchange(ctx, code, oauth2.VerifierOption(f.verifier))
	if err != nil {
		return nil, nil, err
	}
	id, err := s.verifyID(ctx, t)
	if err != nil || id.Nonce != f.nonce || (c.RefreshEnabled && t.RefreshToken == "") {
		return nil, nil, errInvalidIdentity
	}
	s.subject = id.Subject
	s.token = t
	if !c.RefreshEnabled {
		s.token.RefreshToken = ""
		s.deadline = id.Expiry
		if !t.Expiry.IsZero() && t.Expiry.Before(s.deadline) {
			s.deadline = t.Expiry
		}
	}
	if t.Expiry.IsZero() {
		t.Expiry = id.Expiry
	}
	user, err := s.profile(ctx)
	return user, s, err
}

func (s *duoYuCredentials) verifyID(ctx context.Context, t *oauth2.Token) (*oidc.IDToken, error) {
	raw, _ := t.Extra("id_token").(string)
	id, err := s.provider.Verifier(&oidc.Config{ClientID: s.client.ClientID, SupportedSigningAlgs: []string{oidc.RS256}}).Verify(ctx, raw)
	if err != nil || id.Subject == "" || (id.AccessTokenHash != "" && id.VerifyAccessToken(t.AccessToken) != nil) {
		return nil, errInvalidIdentity
	}
	return id, nil
}

func (s *duoYuCredentials) check(ctx context.Context) (*model.Account, error) {
	if s.token.RefreshToken != "" && time.Until(s.token.Expiry) <= 30*time.Second {
		// Supplying just the current refresh token forces one exchange. On an ambiguous
		// response the session is discarded, so the same token is never retried.
		next, err := s.client.TokenSource(ctx, &oauth2.Token{RefreshToken: s.token.RefreshToken}).Token()
		if err != nil {
			return nil, err
		}
		if next.RefreshToken == "" || next.RefreshToken == s.token.RefreshToken || !next.Expiry.After(time.Now()) {
			return nil, errInvalidIdentity
		}
		if next.Extra("id_token") != nil {
			id, err := s.verifyID(ctx, next)
			if err != nil || id.Subject != s.subject || (id.Nonce != "" && id.Nonce != s.nonce) {
				return nil, errInvalidIdentity
			}
		}
		s.token = next
	}
	return s.profile(ctx)
}

func (s *duoYuCredentials) profile(ctx context.Context) (*model.Account, error) {
	info, err := s.provider.UserInfo(ctx, oauth2.StaticTokenSource(s.token))
	if err != nil || info.Subject != s.subject {
		return nil, errInvalidIdentity
	}
	var claims struct {
		Name, Picture string
		Roles         []string
	}
	if err := info.Claims(&claims); err != nil {
		return nil, err
	}
	key := sha256.Sum256([]byte(s.issuer + "\x00" + s.subject))
	user := &model.Account{ID: "duoyu-" + hex.EncodeToString(key[:]), Email: info.Email,
		Username: s.subject, DisplayName: claims.Name, Avatar: claims.Picture, Roles: claims.Roles}
	if slices.Contains(claims.Roles, "admin") {
		user.Permissions = []string{"manage_layout", "manage_accounts"}
	}
	return user, nil
}
