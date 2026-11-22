package api

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"golang.org/x/oauth2"
	"lumehub/internal/auth"
	"lumehub/internal/config"
	"lumehub/internal/store"
)

func TestDuoYuTokenRotation(t *testing.T) {
	for _, mode := range []string{"rotating", "unchanged", "missing", "invalid grant"} {
		t.Run(mode, func(t *testing.T) {
			var issuer string
			var exchanges atomic.Int32
			idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/.well-known/openid-configuration":
					json.NewEncoder(w).Encode(map[string]string{"issuer": issuer, "token_endpoint": issuer + "/token", "userinfo_endpoint": issuer + "/info"})
				case "/token":
					current := fmt.Sprintf("refresh-%d", exchanges.Load())
					if r.FormValue("grant_type") != "refresh_token" || r.FormValue("refresh_token") != current || mode == "invalid grant" {
						w.WriteHeader(http.StatusBadRequest)
						fmt.Fprint(w, `{"error":"invalid_grant"}`)
						return
					}
					n := exchanges.Add(1)
					next := map[string]any{"access_token": fmt.Sprintf("access-%d", n), "token_type": "Bearer", "expires_in": 300}
					switch mode {
					case "rotating":
						next["refresh_token"] = fmt.Sprintf("refresh-%d", n)
					case "unchanged":
						next["refresh_token"] = current
					}
					json.NewEncoder(w).Encode(next)
				case "/info":
					if r.Header.Get("Authorization") != fmt.Sprintf("Bearer access-%d", exchanges.Load()) {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					fmt.Fprint(w, `{"sub":"member","roles":["user"]}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer idp.Close()
			issuer = idp.URL
			ctx := context.Background()
			p, err := oidc.NewProvider(ctx, issuer)
			if err != nil {
				t.Fatal(err)
			}
			credentials := duoYuCredentials{provider: p, issuer: issuer, subject: "member", client: oauthConfig(config.DuoYu{ClientID: "test", RefreshEnabled: true}, p),
				token: &oauth2.Token{RefreshToken: "refresh-0"}}
			for range 2 {
				credentials.token.Expiry = time.Now().Add(-time.Second)
				user, err := credentials.check(ctx)
				if mode != "rotating" {
					if err == nil || user != nil {
						t.Fatal("failed rotation retained access")
					}
					return
				}
				if err != nil || user == nil || user.Username != "member" {
					t.Fatal("rotated credentials could not read the current user")
				}
			}
		})
	}
}

func TestDuoYuReturnURL(t *testing.T) {
	for _, input := range []string{"//elsewhere.test", "https://elsewhere.test", "/api/auth/logout", "/gallery/a/../b", "/gallery/%5Cx"} {
		if got := galleryReturnURL(input).String(); got != "/" {
			t.Errorf("return destination %q accepted", input)
		}
	}
	const gallery = "/gallery/trips?k=local#photo"
	if galleryReturnURL(gallery).String() != gallery {
		t.Fatal("lost gallery query or fragment")
	}
}

func TestOnlyDuoYuCanSignIn(t *testing.T) {
	dir := t.TempDir()
	// Existing installations may still have a password hash in accounts.json.
	accounts := `{"guestAvatarUrl":"/resource/system/custom.svg","accounts":[{"id":"0","email":"old@example.invalid","passwordHash":"historical"}]}`
	if err := os.WriteFile(filepath.Join(dir, "accounts.json"), []byte(accounts), 0600); err != nil {
		t.Fatal(err)
	}
	for name, settings := range map[string]config.DuoYu{"unconfigured": {}, "partial": {ClientID: "partial"}} {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			NewHandler(store.New(dir), auth.New(settings), nil).Register(mux)
			statusReply := httptest.NewRecorder()
			mux.ServeHTTP(statusReply, httptest.NewRequest("GET", "/api/auth/status", nil))
			var status map[string]any
			if err := json.Unmarshal(statusReply.Body.Bytes(), &status); err != nil ||
				status["authenticated"] != false || status["user"] != nil ||
				status["guestAvatarUrl"] != "/resource/system/custom.svg" {
				t.Fatal("old account file must preserve avatar preferences only")
			}
			for _, tc := range []struct {
				method, path string
				want         int
			}{
				{"POST", "/api/auth/duoyu/start", 503},
				{"POST", "/api/auth/login", 404},
				{"POST", "/api/auth/qr/session", 404},
				{"POST", "/api/auth/passkey/register/options", 404},
				{"GET", "/auth/qr/approve", 404},
				{"POST", "/api/auth/accounts", 404},
				{"PATCH", "/api/category/private/layout", 401},
				{"GET", "/api/storage", 401},
			} {
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
				if w.Code != tc.want {
					t.Errorf("%s %s returned %d, want %d", tc.method, tc.path, w.Code, tc.want)
				}
			}
		})
	}
}

func TestDuoYuCallback(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}

	const callback = "http://localhost:5353" + config.DuoYuCallback
	const destination = "/gallery/private?from=link#photo"
	var issuer, nonce, challenge string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		out := json.NewEncoder(w)
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			out.Encode(map[string]string{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "userinfo_endpoint": issuer + "/info"})
		case "/keys":
			out.Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Use: "sig", Algorithm: "RS256"}}})
		case "/token":
			client, secret, ok := r.BasicAuth()
			if !ok || client != "lume" || secret != "test-secret" || r.FormValue("redirect_uri") != callback ||
				oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != challenge {
				http.Error(w, "invalid exchange", 400)
				return
			}
			claims := map[string]any{"iss": issuer, "sub": "subject", "aud": "lume", "exp": time.Now().Add(time.Minute).Unix(), "nonce": nonce}
			switch r.FormValue("code") {
			case "valid":
				hash := sha256.Sum256([]byte("valid"))
				claims["at_hash"] = base64.RawURLEncoding.EncodeToString(hash[:len(hash)/2])
			case "mismatched-hash":
				claims["at_hash"] = "different"
			case "nonce":
				claims["nonce"] = "unrelated"
			case "audience":
				claims["aud"] = "other-project"
			case "expired":
				claims["exp"] = time.Now().Add(-time.Minute).Unix()
			}
			raw, _ := json.Marshal(claims)
			signed, err := signer.Sign(raw)
			if err != nil {
				t.Error(err)
				return
			}
			token, err := signed.CompactSerialize()
			if err != nil {
				t.Error(err)
				return
			}
			out.Encode(map[string]string{"token_type": "Bearer", "access_token": r.FormValue("code"), "id_token": token})
		case "/info":
			sub := "subject"
			if r.Header.Get("Authorization") == "Bearer subject-mismatch" {
				sub = "another-subject"
			}
			out.Encode(map[string]any{"sub": sub, "roles": []string{"user"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer idp.Close()
	issuer = idp.URL
	st := store.New(t.TempDir())
	manager := auth.New(config.DuoYu{Issuer: issuer, ClientID: "lume", ClientSecret: "test-secret", RedirectURL: callback})
	mux := http.NewServeMux()
	NewHandler(st, manager, nil).Register(mux)
	for _, code := range []string{"valid", "mismatched-hash", "nonce", "audience", "expired", "subject-mismatch"} {
		t.Run(code, func(t *testing.T) {
			start := httptest.NewRecorder()
			body, _ := json.Marshal(map[string]string{"returnTo": destination})
			mux.ServeHTTP(start, httptest.NewRequest("POST", "/api/auth/duoyu/start", strings.NewReader(string(body))))
			var reply struct{ URL string }
			if start.Code != 200 || json.Unmarshal(start.Body.Bytes(), &reply) != nil {
				t.Fatal("start failed")
			}
			u, err := url.Parse(reply.URL)
			if err != nil {
				t.Fatal(err)
			}
			params := u.Query()
			nonce, challenge = params.Get("nonce"), params.Get("code_challenge")
			if nonce == "" || challenge == "" || params.Get("code_challenge_method") != "S256" {
				t.Fatal("missing challenge or nonce")
			}
			request := httptest.NewRequest("GET", config.DuoYuCallback+"?code="+code+"&state="+params.Get("state"), nil)
			unbound := httptest.NewRecorder()
			mux.ServeHTTP(unbound, request)
			if !strings.Contains(unbound.Header().Get("Location"), "duoyu_login=expired") {
				t.Fatal("unbound callback accepted")
			}
			request.AddCookie(start.Result().Cookies()[0])
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, request)
			location := w.Header().Get("Location")
			if code == "valid" && location != destination || code != "valid" && !strings.Contains(location, "duoyu_login=failed") {
				t.Fatalf("unexpected callback result %q", location)
			}
			session := false
			for _, cookie := range w.Result().Cookies() {
				if cookie.Name == "lumehub_session" && cookie.HttpOnly {
					session = true
					readStatus := func() map[string]any {
						r := httptest.NewRequest("GET", "/api/auth/status", nil)
						r.AddCookie(cookie)
						reply := httptest.NewRecorder()
						mux.ServeHTTP(reply, r)
						var status map[string]any
						if reply.Code != 200 || json.Unmarshal(reply.Body.Bytes(), &status) != nil {
							t.Fatal("invalid session status")
						}
						return status
					}
					status := readStatus()
					profile, ok := status["user"].(map[string]any)
					if !ok || profile["username"] != "subject" || status["authenticated"] != true {
						t.Fatal("status and profile disagree")
					}
					logout := httptest.NewRequest("POST", "/api/auth/logout", nil)
					logout.AddCookie(cookie)
					mux.ServeHTTP(httptest.NewRecorder(), logout)
					status = readStatus()
					if status["authenticated"] != false || status["user"] != nil {
						t.Fatal("logged-out session retained profile")
					}
				}
			}
			if session != (code == "valid") {
				t.Fatal("unexpected session cookie")
			}
			replay := httptest.NewRecorder()
			mux.ServeHTTP(replay, request)
			if !strings.Contains(replay.Header().Get("Location"), "duoyu_login=expired") {
				t.Fatal("consumed callback accepted")
			}
		})
	}
}
