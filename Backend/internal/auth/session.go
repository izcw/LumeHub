package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"lumehub/internal/config"
	"lumehub/internal/model"
)

const (
	cookieName           = "lumehub_session"
	sessionBytes         = 32
	defaultTTL           = 7 * 24 * time.Hour
	profileCheckInterval = 15 * time.Second
)

type sessionRec struct {
	mu        sync.Mutex
	Expires   time.Time
	Profile   *model.Account
	nextCheck time.Time
	check     func(context.Context) (*model.Account, error)
}

type Manager struct {
	DuoYu      config.DuoYu
	mu         sync.Mutex
	ttl        time.Duration
	tokens     map[string]*sessionRec
	viewGrants map[string]viewGrantRec

	viewLockout *viewPasswordLockoutStore
}

func New(settings config.DuoYu) *Manager {
	ttl := defaultTTL
	if s := strings.TrimSpace(os.Getenv("LUMEHUB_SESSION_HOURS")); s != "" {
		if h, err := strconv.Atoi(s); err == nil && h > 0 {
			ttl = time.Duration(h) * time.Hour
		}
	}
	return &Manager{
		DuoYu:       settings,
		ttl:         ttl,
		tokens:      make(map[string]*sessionRec),
		viewLockout: newViewPasswordLockoutStore(),
	}
}

func (m *Manager) Valid(r *http.Request) bool {
	user, _, _ := m.DuoYuSession(r)
	return user != nil
}

func (m *Manager) CreateDuoYuSession(profile *model.Account, expires time.Time, check func(context.Context) (*model.Account, error)) (string, time.Time) {
	if limit := time.Now().Add(m.ttl); expires.IsZero() || limit.Before(expires) {
		expires = limit
	}
	b := make([]byte, sessionBytes)
	rand.Read(b)
	token := hex.EncodeToString(b)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gcUnlocked()
	m.tokens[token] = &sessionRec{Profile: profile, Expires: expires, nextCheck: time.Now().Add(profileCheckInterval), check: check}
	return token, expires
}

func (m *Manager) DuoYuSession(r *http.Request) (profile *model.Account, expires, nextCheck time.Time) {
	token := m.TokenFromRequest(r)
	m.mu.Lock()
	rec := m.tokens[token]
	m.mu.Unlock()
	if rec == nil {
		return nil, time.Time{}, time.Time{}
	}
	// A rotating refresh token may be consumed only once, even across parallel requests.
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if !time.Now().Before(rec.Expires) {
		m.Invalidate(token)
		return nil, time.Time{}, time.Time{}
	}
	m.mu.Lock()
	active := m.tokens[token] == rec
	m.mu.Unlock()
	if !active {
		return nil, time.Time{}, time.Time{}
	}
	if !time.Now().Before(rec.nextCheck) {
		// One cancelled thumbnail request must not cancel a shared session refresh.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 6*time.Second)
		defer cancel()
		profile, err := rec.check(ctx)
		if err != nil || profile == nil {
			m.Invalidate(token)
			return nil, time.Time{}, time.Time{}
		}
		rec.Profile = profile
		rec.nextCheck = time.Now().Add(profileCheckInterval)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tokens[token] != rec || !time.Now().Before(rec.Expires) {
		return nil, time.Time{}, time.Time{}
	}
	return rec.Profile, rec.Expires, rec.nextCheck
}

func (m *Manager) Invalidate(token string) {
	if token == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, token)
}

func (m *Manager) SecureCookies() bool {
	return strings.HasPrefix(m.DuoYu.RedirectURL, "https://") || os.Getenv("LUMEHUB_COOKIE_SECURE") == "1" || os.Getenv("LUMEHUB_COOKIE_SECURE") == "true"
}

func (m *Manager) SetSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	maxAge := int(time.Until(expires).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   m.SecureCookies(),
	})
}

func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   m.SecureCookies(),
	})
}

func (m *Manager) TokenFromRequest(r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func (m *Manager) gcUnlocked() {
	now := time.Now()
	for k, rec := range m.tokens {
		if now.After(rec.Expires) {
			delete(m.tokens, k)
		}
	}
	m.initViewGrants()
	m.gcViewGrantsUnlocked()
}
