package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lumehub/internal/auth"
	"lumehub/internal/config"
	"lumehub/internal/model"
	"lumehub/internal/store"
)

func TestShortLinkAliasRoundTrip(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "resource", "docs")
	if err := os.MkdirAll(filepath.Join(folder, "original"), 0755); err != nil {
		t.Fatal(err)
	}
	for file, body := range map[string]string{
		filepath.Join(dir, "categories.json"):          `{"categories":[{"id":1,"name":"Main","subcategories":[{"id":2,"name":"Docs","folderKey":"docs","public":true}]}]}`,
		filepath.Join(folder, "items.json"):            `{"items":[{"id":"1","filename":"original/file.docx","linkName":"file.docx"},{"id":"2","filename":"original/old.pdf","linkName":"old.pdf"}]}`,
		filepath.Join(folder, "original", "file.docx"): "sample",
	} {
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	st := store.New(dir)
	manager := auth.New(config.DuoYu{})
	mux := http.NewServeMux()
	NewHandler(st, manager, nil).Register(mux)
	mux.Handle("/resource/", http.StripPrefix("/resource/", auth.ResourceDir(manager, st, http.Dir(filepath.Dir(folder)))))
	token, expiry := manager.CreateDuoYuSession(&model.Account{Permissions: []string{"manage_layout"}}, time.Time{}, nil)
	login := httptest.NewRecorder()
	manager.SetSessionCookie(login, token, expiry)
	patch := func(name string) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(map[string]string{"linkName": name})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("PATCH", "/api/category/docs/items/1", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(login.Result().Cookies()[0])
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	open := func(path string) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 || rec.Body.String() != "sample" {
			t.Fatalf("short link %q returned %d", path, rec.Code)
		}
	}
	open("/resource/file")
	open("/resource/file.docx")
	for _, alias := range []string{"release_v2.1.final", "download.tar.gz", "draft.docx", "资料_01#A", ".note", "v1..v2"} {
		rec := patch(alias + ".docx")
		var item model.ItemDTO
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &item) != nil {
			t.Fatalf("save %q returned %d: %s", alias, rec.Code, rec.Body.String())
		}
		if item.ShortURL != "/resource/"+url.PathEscape(alias) {
			t.Fatalf("short URL = %q for %q", item.ShortURL, alias)
		}
		open(item.ShortURL)
	}
	for _, tc := range []struct {
		name string
		code int
	}{
		{"old.pdf.docx", 409}, {"OLD.docx", 409}, {"docs.docx", 409}, {"..docx", 400}, {"a/b.docx", 400},
	} {
		if rec := patch(tc.name); rec.Code != tc.code {
			t.Errorf("save %q returned %d, want %d", tc.name, rec.Code, tc.code)
		}
	}
}
