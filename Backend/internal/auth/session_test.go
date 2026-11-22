package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"lumehub/internal/config"
	"lumehub/internal/model"
)

// Several requests can arrive together when the gallery loads its thumbnails.
func TestConcurrentSessionRecheck(t *testing.T) {
	for _, scenario := range []string{"demotion", "refresh failed", "logout during refresh"} {
		t.Run(scenario, func(t *testing.T) {
			manager := New(config.DuoYu{})
			started, release := make(chan struct{}), make(chan struct{})
			var checks atomic.Int32
			token, _ := manager.CreateDuoYuSession(&model.Account{Roles: []string{"admin"}}, time.Time{}, func(context.Context) (*model.Account, error) {
				if checks.Add(1) == 1 {
					close(started)
				}
				<-release
				if scenario == "refresh failed" {
					return nil, errors.New("token exchange failed")
				}
				return &model.Account{Roles: []string{"user"}}, nil
			})
			manager.tokens[token].nextCheck = time.Now().Add(-time.Second)
			const parallel = 12
			results := make(chan *model.Account, parallel)
			for range parallel {
				go func() {
					r := httptest.NewRequest("GET", "/", nil)
					r.AddCookie(&http.Cookie{Name: cookieName, Value: token})
					user, _, _ := manager.DuoYuSession(r)
					results <- user
				}()
			}
			<-started
			if scenario == "logout during refresh" {
				manager.Invalidate(token)
			}
			close(release)
			for range parallel {
				user := <-results
				if scenario == "demotion" {
					if user == nil || len(user.Roles) != 1 || user.Roles[0] != "user" {
						t.Fatal("old role returned to a concurrent caller")
					}
				} else if user != nil {
					t.Fatal("invalidated session returned to a concurrent caller")
				}
			}
			if n := checks.Load(); n != 1 {
				t.Fatalf("ran %d rechecks, want one", n)
			}
		})
	}
}
