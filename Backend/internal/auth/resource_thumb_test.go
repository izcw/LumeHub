package auth

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"lumehub/internal/config"
	"lumehub/internal/model"
	"lumehub/internal/store"
)

func TestOnDemandThumbnail(t *testing.T) {
	dir := t.TempDir()
	categories := `{"categories":[{"key":"main","subcategories":[{"folderKey":"lab","encrypted":true,"encryptedPasswordHash":"` + model.HashPasswordUTF8("view") + `"}]}]}`
	writePolicyFixture(t, dir, "lab", "photo", categories)
	folder := filepath.Join(dir, "resource", "lab")
	source := filepath.Join(folder, "original", "photo.jpg")
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 1440, 900))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	st := store.New(dir)
	items, err := st.ReadItems("lab")
	if err != nil || len(items) != 1 {
		t.Fatal(err)
	}
	rel := st.ItemThumbnailRel("lab", items[0])
	if rel != "thumb/preview/id1.jpg" {
		t.Fatal(rel)
	}
	handler := ResourceDir(New(config.DuoYu{}), st, http.Dir(filepath.Dir(folder)))
	get := func(rel, key, etag string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/main/lab/"+rel+"?k="+key, nil)
		req.Header.Set("If-None-Match", etag)
		handler.ServeHTTP(rec, req)
		return rec
	}
	rec := get(rel, "view", "")
	cfg, err := jpeg.DecodeConfig(rec.Body)
	if rec.Code != 200 || err != nil || cfg.Width != 720 || cfg.Height != 450 {
		t.Fatalf("preview: status=%d size=%dx%d err=%v", rec.Code, cfg.Width, cfg.Height, err)
	}
	tag := rec.Header().Get("ETag")
	if tag == "" || get(rel, "view", tag).Code != 304 || get(rel, "", tag).Code != 403 {
		t.Fatal("cached preview must still require a valid view key")
	}
	if get("thumb/preview/unknown.jpg", "view", "").Code != 404 {
		t.Fatal("unindexed preview was served")
	}
	if _, err := os.Stat(filepath.Join(folder, "thumb")); !os.IsNotExist(err) {
		t.Fatal("preview wrote into the gallery")
	}
	if err := os.WriteFile(source, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if get(rel, "view", tag).Code != 404 {
		t.Fatal("served a stale preview after the source changed")
	}
}

func TestRewriteResourcePathByAlias_thumbnailNotMappedToOriginal(t *testing.T) {
	dir := t.TempDir()
	jilu := filepath.Join(dir, "resource", "jilu")
	if err := os.MkdirAll(filepath.Join(jilu, "thumb"), 0o755); err != nil {
		t.Fatal(err)
	}
	itemsJSON := `{"items":[{"id":"ff6c59dcb698_20260529","filename":"original/ff6c59dcb698_20260529.mp4","linkName":"ff6c59dcb698_20260529.mp4","thumbnail":"thumb/ff6c59dcb698_20260529.jpg"}]}`
	if err := os.WriteFile(filepath.Join(jilu, "items.json"), []byte(itemsJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	st := store.New(dir)
	got, ok := rewriteResourcePathByAlias(st, "jilu", []string{"thumb", "ff6c59dcb698_20260529.jpg"})
	if !ok {
		t.Fatal("expected rewrite")
	}
	want := "/jilu/thumb/ff6c59dcb698_20260529.jpg"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestEditedItemKeepsOriginalDownload(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "resource", "photos")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	item := `{"items":[{"filename":"original/upload.png","editedFilename":"edited/upload.jpg","useEdited":true,"linkName":"photo.png"}]}`
	if err := os.WriteFile(filepath.Join(folder, "items.json"), []byte(item), 0o644); err != nil {
		t.Fatal(err)
	}
	st := store.New(dir)
	for _, tc := range []struct {
		path []string
		want string
	}{
		{[]string{"original", "upload.png"}, "/photos/original/upload.png"},
		{[]string{"photo.png"}, "/photos/edited/upload.jpg"},
	} {
		if got, ok := rewriteResourcePathByAlias(st, "photos", tc.path); !ok || got != tc.want {
			t.Errorf("resolve %v = %q, want %q", tc.path, got, tc.want)
		}
	}
}
