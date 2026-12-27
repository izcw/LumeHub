package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"lumehub/internal/auth"
	"lumehub/internal/config"
	"lumehub/internal/model"
	"lumehub/internal/store"
)

func TestEditorAccessAndRevision(t *testing.T) {
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	categories := `{"categories":[{"id":1,"name":"Main","subcategories":[{"id":2,"name":"Documents","folderKey":"docs","encrypted":true,"encryptedPasswordHash":"` + model.HashPasswordUTF8("test") + `"}]}]}`
	must(os.WriteFile(filepath.Join(dir, "categories.json"), []byte(categories), 0600))
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	file, err := zw.Create("before.txt")
	must(err)
	_, err = io.WriteString(file, "demo")
	must(err)
	must(zw.Close())
	st := store.New(dir)
	item, err := st.SaveUploadedFile("docs", "demo.zip", bytes.NewReader(buf.Bytes()))
	must(err)
	manager := auth.New(config.DuoYu{})
	mux := http.NewServeMux()
	NewHandler(st, manager, nil).Register(mux)
	session := func(id string, perms ...string) *http.Cookie {
		token, expiry := manager.CreateDuoYuSession(&model.Account{ID: id, Permissions: perms}, time.Time{}, nil)
		rec := httptest.NewRecorder()
		manager.SetSessionCookie(rec, token, expiry)
		return rec.Result().Cookies()[0]
	}
	admin := session("test-editor", "manage_layout")
	grant, _ := manager.CreateViewGrant("docs")
	url := "/api/category/docs/items/" + item.ID
	query := "?k=" + grant
	request := func(method, path, contentType string, body io.Reader, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, body)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s response %d, want %d: %s", method, rec.Code, want, rec.Body.String())
		}
		return rec
	}
	request("GET", url+"/editor"+query, "", nil, nil, 401)
	request("GET", url+"/editor"+query, "", nil, session("guest"), 403)
	request("GET", url+"/editor?k=expired", "", nil, admin, 403)
	request("PATCH", url, "application/json", strings.NewReader(`{"title":"denied"}`), admin, 403)
	info := func() editorInfo {
		rec := request("GET", url+"/editor"+query, "", nil, admin, 200)
		if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("editor details must not be cached")
		}
		var result editorInfo
		must(json.Unmarshal(rec.Body.Bytes(), &result))
		return result
	}
	first := info()
	if len(first.Entries) != 1 || first.Entries[0].Name != "before.txt" || first.UpdatedAt != item.UpdatedAt {
		t.Fatal(first)
	}
	action := func(mode, rev string, want int) {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		must(form.WriteField("expectedUpdatedAt", rev))
		must(form.WriteField("saveMode", mode))
		must(form.WriteField("action", `{"archive":{"changes":{"0":"after.txt"},"add":["extra.txt"]}}`))
		addition, err := form.CreateFormFile("addition", "extra.txt")
		must(err)
		_, err = io.WriteString(addition, "added")
		must(err)
		must(form.Close())
		request("PATCH", url+query, form.FormDataContentType(), &body, admin, want)
	}
	action("replace", first.UpdatedAt, 400)
	action("edit", first.UpdatedAt, 200)
	action("edit", first.UpdatedAt, 412)
	edited := info()
	if len(edited.Entries) != 2 || edited.Entries[0].Name != "after.txt" || edited.Entries[1].Name != "extra.txt" || edited.UpdatedAt == first.UpdatedAt {
		t.Fatal(edited)
	}
	revert := func(revision string, want int) {
		data, err := json.Marshal(map[string]any{"expectedUpdatedAt": revision, "revertEdited": true})
		must(err)
		request("PATCH", url+query, "application/json", bytes.NewReader(data), admin, want)
	}
	revert(first.UpdatedAt, 412)
	revert(edited.UpdatedAt, 200)
	if restored := info(); len(restored.Entries) != 1 || restored.Entries[0].Name != "before.txt" {
		t.Fatal(restored)
	}

	t.Run("chunked replacement keeps editor access and item identity", func(t *testing.T) {
		current := info()
		root := url + "/upload/session"
		generic := "/api/category/docs/upload/session"
		create := `{"filename":"demo.zip","size":` + strconv.Itoa(buf.Len()) + `,"key":"aaaaaaaabbbbbbbbccccccccdddddddd","saveMode":"edit","expectedUpdatedAt":"` + current.UpdatedAt + `"}`
		post := func(path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
			t.Helper()
			return request("POST", path, "application/json", strings.NewReader(body), cookie, want)
		}
		post(root, create, admin, 403)
		post(root+query, create, session("other"), 403)
		post(generic, create, admin, 400)
		post(root+query, `{"filename":"demo.zip","size":1}`, admin, 400)
		post(root+query, strings.Replace(create, "demo.zip", "demo.jpg", 1), admin, 400)
		post(root+query, strings.Replace(create, current.UpdatedAt, "outdated", 1), admin, 412)
		rec := post(root+query, create, admin, 200)
		var response struct {
			UploadID string `json:"uploadId"`
		}
		must(json.Unmarshal(rec.Body.Bytes(), &response))
		path := root + "/" + response.UploadID
		other := session("another-editor", "manage_layout")
		generic += "/" + response.UploadID
		wrong := "/api/category/docs/items/other/upload/session/" + response.UploadID
		assertScoped := func() {
			t.Helper()
			request("GET", path+query, "", nil, nil, 401)
			request("GET", path, "", nil, admin, 403)
			request("GET", path+query, "", nil, other, 404)
			request("GET", wrong+query, "", nil, admin, 404)
			request("GET", generic+query, "", nil, admin, 404)
			request("DELETE", generic+query, "", nil, admin, 404)
			post(generic+"/complete"+query, "{}", admin, 404)
			post(path+"/complete", "{}", admin, 403)
			request("PUT", path+"/chunk/0", "", nil, admin, 403)
			request("PUT", path+"/chunk/0"+query, "", nil, other, 404)
		}
		assertScoped()
		request("PUT", path+"/chunk/0"+query, "application/octet-stream", bytes.NewReader(buf.Bytes()), admin, 204)
		complete := `{"saveMode":"edit","expectedUpdatedAt":"` + current.UpdatedAt + `","fields":{"title":"updated","tags":["Docs"]}}`
		post(path+"/complete"+query, strings.Replace(complete, `"edit"`, `"replace"`, 1), admin, 400)
		post(path+"/complete"+query, "{}", admin, 400)
		if before, ok := st.ActiveItem("docs", item.ID); !ok || before.UpdatedAt != current.UpdatedAt {
			t.Fatal("premature write")
		}
		var saved model.ItemDTO
		must(json.Unmarshal(post(path+"/complete"+query, complete, admin, 200).Body.Bytes(), &saved))
		if saved.ID != item.ID || !saved.UseEdited || saved.Title != "updated" || saved.UpdatedAt == current.UpdatedAt {
			t.Fatal(saved)
		}
		assertScoped()
		replay := post(path+"/complete"+query, complete, admin, 200)
		if !strings.Contains(replay.Body.String(), saved.UpdatedAt) {
			t.Fatal("repeat commit wrote new version")
		}
		status := request("GET", path+query, "", nil, admin, 200)
		if !strings.Contains(status.Body.String(), `"completed"`) || !strings.Contains(status.Header().Get("Cache-Control"), "no-store") {
			t.Fatal(status.Body.String())
		}
		if items, e := st.ReadItems("docs"); e != nil || len(items) != 1 {
			t.Fatal(items, e)
		}
	})
}
