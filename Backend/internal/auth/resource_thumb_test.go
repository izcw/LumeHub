package auth

import (
	"os"
	"path/filepath"
	"testing"

	"lumehub/internal/store"
)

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
