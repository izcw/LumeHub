package store

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testPhoto(t *testing.T, w, h int) *bytes.Reader {
	t.Helper()
	var b bytes.Buffer
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	im.Set(1, 1, color.White)
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	return bytes.NewReader(b.Bytes())
}

func TestPreviewFollowsVersion(t *testing.T) {
	s := testGallery(t)
	raw := []byte("motion")
	it, err := s.SaveUploadedFileWithRaw("lab", "photo.png", testPhoto(t, 90, 50), "motion.mov", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	photo, err := s.SetItemThumbnailFromReader("lab", it.ID, testPhoto(t, 55, 31), 0)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(s.DataDir(), "resource", "lab")
	load := func(rel string) []byte {
		t.Helper()
		b, e := os.ReadFile(filepath.Join(root, rel))
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	original, cover := load(photo.Filename), load(photo.Thumbnail)
	patch := PatchCategoryItemInput{File: testPhoto(t, 20, 45), Filename: "edited.png", SaveAsEdited: true, ExpectedUpdatedAt: &photo.UpdatedAt}
	edited, err := s.PatchCategoryItem("lab", it.ID, patch)
	if err != nil || !edited.UseEdited || edited.OriginalThumbnail != photo.Thumbnail || !strings.HasPrefix(edited.Thumbnail, "thumb/edited/") {
		t.Fatal(edited, err)
	}
	if !bytes.Equal(load(photo.Thumbnail), cover) || !bytes.Equal(load(it.RawFilename), raw) {
		t.Fatal("lost original files")
	}
	if err = os.Remove(filepath.Join(root, edited.Thumbnail)); err != nil {
		t.Fatal(err)
	}
	if got := s.ItemThumbnailRel("lab", edited); got != PreviewPrefix+it.ID+".jpg" {
		t.Fatal("stale thumbnail", got)
	}
	b, err := s.ItemPreview(context.Background(), "lab", it.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != 20 || cfg.Height != 45 {
		t.Fatal(cfg, err)
	}
	reverted, err := s.PatchCategoryItem("lab", it.ID, PatchCategoryItemInput{RevertEdited: true, ExpectedUpdatedAt: &edited.UpdatedAt})
	if err != nil || reverted.UseEdited || reverted.OriginalThumbnail != "" || reverted.Thumbnail != photo.Thumbnail {
		t.Fatal(reverted, err)
	}
	if !bytes.Equal(load(reverted.Thumbnail), cover) || !bytes.Equal(load(it.Filename), original) {
		t.Fatal("original changed after revert")
	}
}

func TestConcurrentEditRejectsStaleOutput(t *testing.T) {
	s := testGallery(t)
	it, err := s.SaveUploadedFile("lab", "x.txt", strings.NewReader("original"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PatchCategoryItem("lab", it.ID, PatchCategoryItemInput{SaveAsEdited: true, Filename: "edited.txt", ExpectedUpdatedAt: &it.UpdatedAt, Render: func(name string) error {
		_, e := s.PatchCategoryItem("lab", it.ID, PatchCategoryItemInput{SetTitle: true, Title: "saved meanwhile"})
		if e != nil {
			return e
		}
		return os.WriteFile(name, []byte("outdated"), 0600)
	}})
	if !errors.Is(err, ErrItemChanged) {
		t.Fatal(err)
	}
	current, f, err := s.OpenItemForEdit("lab", it.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if current.Title != "saved meanwhile" || current.UseEdited {
		t.Fatal(current)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(s.DataDir(), ".lumehub-stage-*")); len(leftovers) > 0 {
		t.Fatal(leftovers)
	}
}

func TestEditRollback(t *testing.T) {
	s := testGallery(t)
	it, err := s.SaveUploadedFile("lab", "a.png", testPhoto(t, 36, 20))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(s.DataDir(), "resource", "lab")
	dst := filepath.Join(root, it.Filename)
	original, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	// Block the poster destination. The main file has already been installed when this fails.
	if err = os.Mkdir(filepath.Join(root, "thumb", it.ID+".jpg"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchCategoryItem("lab", it.ID, PatchCategoryItemInput{File: testPhoto(t, 18, 20), Filename: "b.png", ReplaceOriginal: true, Poster: testPhoto(t, 50, 40)}); err == nil {
		t.Fatal("expected error")
	}
	got, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("did not restore previous file", err)
	}
	items, err := s.ReadItems("lab")
	if err != nil || len(items) != 1 || items[0].UpdatedAt != it.UpdatedAt {
		t.Fatal(items, err)
	}
}
