package editor

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipFixture(t *testing.T, names ...string) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "source-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	w := zip.NewWriter(f)
	if err = w.SetComment("keep this"); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(name, "/") {
			if _, err := io.WriteString(entry, "content of "+name); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestZIPRoundTrip(t *testing.T) {
	src := zipFixture(t, "photos/", "photos/1.jpg", "comment.txt", "note.md")
	before, err := ListZIP(src)
	if err != nil || len(before) != 3 || before[0].Index != 1 {
		t.Fatal(before, err)
	}
	dst := filepath.Join(t.TempDir(), "edited.zip")
	edit := ArchiveEdit{Changes: map[int]string{1: "封面/一.jpg", 2: ""}, Add: []string{"notes/补充.txt"}}
	files := []Addition{func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("new")), nil }}
	if err := edit.Render(context.Background(), src, dst, files); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if z.Comment != "keep this" || len(z.File) != 4 {
		t.Fatal("archive lost entries or comment")
	}
	for name, want := range map[string]string{"封面/一.jpg": "content of photos/1.jpg", "note.md": "content of note.md", "notes/补充.txt": "new"} {
		r, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", name, b, err)
		}
	}
	after, err := ListZIP(src)
	if err != nil || len(after) != 3 || after[0] != before[0] {
		t.Fatal(after, err)
	}
}

func TestZIPValidation(t *testing.T) {
	src := zipFixture(t, "a", "folder/b")
	for _, tc := range []struct {
		next string
		want error
	}{
		{"../escape", ErrArchive}, {"D:/foo", ErrArchive}, {"not\\local", ErrArchive}, {"//a", ErrArchive},
		{"folder", ErrDuplicate}, {"folder/B", ErrDuplicate}, {"folder/b/c", ErrDuplicate},
	} {
		dst := filepath.Join(t.TempDir(), "edited.zip")
		e := ArchiveEdit{Changes: map[int]string{0: tc.next}}
		if err := e.Render(context.Background(), src, dst, nil); !errors.Is(err, tc.want) {
			t.Errorf("%q: %v", tc.next, err)
		}
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Fatal("wrote invalid result")
		}
	}
	for _, edit := range []ArchiveEdit{{}, {Add: []string{"missing"}}, {Changes: map[int]string{0: "", 1: ""}}, {Changes: map[int]string{9: "a"}}} {
		if err := edit.Render(context.Background(), src, filepath.Join(t.TempDir(), "out.zip"), nil); !errors.Is(err, os.ErrInvalid) {
			t.Fatal(err)
		}
	}
	if _, err := ListZIP(zipFixture(t, "../unsafe")); !errors.Is(err, ErrArchive) {
		t.Fatal(err)
	}
}
