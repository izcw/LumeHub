package store

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPreviewRecovery(t *testing.T) {
	s := testGallery(t)
	it, e := s.SaveUploadedFile("lab", "source.png", testPhoto(t, 310, 230))
	if e != nil {
		t.Fatal(e)
	}
	poster, e := s.PatchCategoryItem("lab", it.ID, PatchCategoryItemInput{Poster: testPhoto(t, 82, 64), ExpectedUpdatedAt: &it.UpdatedAt})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.PatchCategoryItem("lab", it.ID, PatchCategoryItemInput{Poster: testPhoto(t, 50, 50), ExpectedUpdatedAt: &it.UpdatedAt}); !errors.Is(e, ErrItemChanged) {
		t.Fatal(e)
	}
	check := func(w, h int) {
		t.Helper()
		b, e := s.ItemPreview(t.Context(), "lab", it.ID)
		if e != nil {
			t.Fatal(e)
		}
		cfg, e := jpeg.DecodeConfig(bytes.NewReader(b))
		if e != nil || cfg.Width != w || cfg.Height != h {
			t.Fatalf("got %v, want %dx%d: %v", cfg, w, h, e)
		}
	}
	check(82, 64)
	// An interrupted transfer may leave a non-empty file that fails to decode.
	bad := filepath.Join(s.dataDir, "resource", "lab", poster.Thumbnail)
	if e = os.WriteFile(bad, []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	check(310, 230)
	if b, e := os.ReadFile(bad); e != nil || string(b) != "broken" {
		t.Fatal("preview changed stored cover", e)
	}
}

func TestCanceledPreviewLeavesQueue(t *testing.T) {
	s := testGallery(t)
	it, e := s.SaveUploadedFile("lab", "test.png", testPhoto(t, 40, 40))
	if e != nil {
		t.Fatal(e)
	}
	if e = acquireRasterSlot(t.Context()); e != nil {
		t.Fatal(e)
	}
	defer releaseRasterSlot()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := s.ItemPreview(ctx, "lab", it.ID); done <- err }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled request waited for active decoder")
	}
}
