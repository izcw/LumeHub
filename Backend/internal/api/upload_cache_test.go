package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestUploadReplayReplacementAndTrashCache(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "resource", "lab"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "categories.json"), []byte(`{"categories":[{"id":1,"name":"Main","key":"main","subcategories":[{"id":2,"name":"Lab","folderKey":"lab","public":true}]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	st := store.New(dir)
	manager := auth.New(config.DuoYu{})
	mux := http.NewServeMux()
	NewHandler(st, manager, nil).Register(mux)
	mux.Handle("/resource/", http.StripPrefix("/resource/", auth.ResourceDir(manager, st, http.Dir(filepath.Join(dir, "resource")))))
	login := func(owner string) *http.Cookie {
		token, expiry := manager.CreateDuoYuSession(&model.Account{ID: owner, Permissions: []string{"manage_layout", "manage_accounts"}}, time.Time{}, nil)
		rec := httptest.NewRecorder()
		manager.SetSessionCookie(rec, token, expiry)
		return rec.Result().Cookies()[0]
	}
	admin := login("admin")
	call := func(cookie *http.Cookie, method, path, body, tag string, code int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if tag != "" {
			req.Header.Set("If-None-Match", tag)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, code, rec.Body.String())
		}
		return rec
	}
	api := "/api/category/lab"
	start := api + "/upload/session"
	created := call(admin, "POST", start, `{"filename":"item.txt","size":3,"key":"aaaabbbbccccddddeeeeffff00001111"}`, "", 200)
	var response struct {
		UploadID string `json:"uploadId"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	session := start + "/" + response.UploadID
	call(login("other"), "GET", session, "", "", 404)
	call(nil, "GET", session, "", "", 401)
	call(admin, "PUT", session+"/chunk/0", "old", "", 204)
	done := call(admin, "POST", session+"/complete", "{}", "", 200)
	var dto model.ItemDTO
	if err := json.Unmarshal(done.Body.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	for _, reply := range []*httptest.ResponseRecorder{
		call(admin, "GET", session, "", "", 200), call(admin, "POST", session+"/complete", "{}", "", 200),
	} {
		if !strings.Contains(reply.Body.String(), dto.ID) || !strings.Contains(reply.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("completion replay")
		}
	}
	if items, _ := st.ReadItems("lab"); len(items) != 1 {
		t.Fatal("created duplicate")
	}
	tag := ""
	for _, body := range []string{"old", "two", "new"} {
		if tag != "" {
			if _, err := st.PatchCategoryItem("lab", dto.ID, store.PatchCategoryItemInput{File: strings.NewReader(body), Filename: "item.txt", ReplaceOriginal: true}); err != nil {
				t.Fatal(err)
			}
		}
		res := call(nil, "GET", dto.URL, "", tag, 200)
		if res.Body.String() != body || !strings.Contains(res.Header().Get("Cache-Control"), "no-cache") {
			t.Fatal(res.Body.String(), res.Header())
		}
		tag = res.Header().Get("ETag")
		if tag == "" {
			t.Fatal("empty validator")
		}
		call(nil, "GET", dto.URL, "", tag, 304)
		if got := call(nil, "GET", dto.ShortURL, "", "", 200); got.Body.String() != body {
			t.Fatal("stale short link")
		}
	}
	if err := st.MoveCategoryItemToTrash("lab", dto.ID); err != nil {
		t.Fatal(err)
	}
	call(admin, "GET", session, "", "", 410)
	for _, path := range []string{dto.URL, dto.ShortURL, strings.Replace(dto.URL, "/main/", "/", 1)} {
		call(nil, "GET", path, "", tag, 404)
		call(admin, "GET", path, "", tag, 404)
	}
	list := call(admin, "GET", "/api/trash", "", "", 200)
	var deleted []model.TrashItemDTO
	if err := json.Unmarshal(list.Body.Bytes(), &deleted); err != nil || len(deleted) != 1 {
		t.Fatal(err, list.Body.String())
	}
	recovery := deleted[0].URL
	call(nil, "GET", recovery, "", "", 401)
	if rec := call(admin, "GET", recovery, "", "", 200); rec.Body.String() != "new" || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(rec.Body.String())
	}
	if _, err := st.RestoreTrashItem("lab", dto.ID); err != nil {
		t.Fatal(err)
	}
	call(admin, "GET", recovery, "", "", 404)
	call(nil, "GET", dto.URL, "", "", 200)
}
