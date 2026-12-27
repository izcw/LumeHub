package store

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestResumableThumbnailRetry(t *testing.T) {
	s := testGallery(t)
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(testPhoto(t, 400, 300)); err != nil {
		t.Fatal(err)
	}
	// Two chunks. Alter the final one without changing the declared length.
	data := append(buf.Bytes(), make([]byte, uploadSessionChunkDefault)...)
	// A single original fits but billing both the chunks and original would fail.
	if _, err := s.PatchStorageQuota(int64(len(data)) + 128*1024); err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	id, n, err := s.CreateUploadSession("lab", "scene.png", int64(len(data)), hash)
	if err != nil {
		t.Fatal(err)
	}
	write := func(index int, p []byte) {
		t.Helper()
		if err := s.WriteUploadChunk(id, "lab", index, bytes.NewReader(p)); err != nil {
			t.Fatal(err)
		}
	}
	write(0, data[:n])
	if _, _, e := s.CompleteUploadSession(id, "lab", ""); !errors.Is(e, ErrUploadBadChunk) {
		t.Fatal(e)
	}
	bad := bytes.Clone(data[n:])
	bad[0] ^= 1
	write(1, bad)
	if _, _, e := s.CompleteUploadSession(id, "lab", ""); !errors.Is(e, ErrUploadHashMismatch) {
		t.Fatal(e)
	}
	if st, e := s.UploadSessionGetStatus(id, "lab"); e != nil || len(st.Received) != 2 {
		t.Fatal(st, e)
	}
	if items, _ := s.ReadItems("lab"); len(items) != 0 {
		t.Fatal("partial upload was published")
	}
	write(1, data[n:])
	// Two clients finishing the same session must create exactly one item.
	result := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			it, sum, e := s.CompleteUploadSession(id, "lab", hash)
			if e == nil && (it.Thumbnail == "" || sum != hash) {
				e = errors.New("missing thumbnail or checksum")
			}
			result <- e
		}()
	}
	successes := 0
	for i := 0; i < 2; i++ {
		if e := <-result; e == nil {
			successes++
		} else if !errors.Is(e, ErrUploadFinalizing) && !errors.Is(e, os.ErrNotExist) {
			t.Fatal(e)
		}
	}
	items, e := s.ReadItems("lab")
	if successes != 1 || e != nil || len(items) != 1 {
		t.Fatal(successes, items, e)
	}
	status, e := s.StorageStatus()
	if e != nil || status.UsedBytes < int64(len(data)) || status.UsedBytes >= status.QuotaBytes {
		t.Fatal("incorrect committed usage", status, e)
	}
	it := items[0]
	src, e := os.ReadFile(filepath.Join(s.dataDir, "resource", "lab", it.Filename))
	if e != nil || !bytes.Equal(src, data) {
		t.Fatal("changed original", e)
	}
	if _, e := os.Stat(s.uploadSessionDir(id)); !os.IsNotExist(e) {
		t.Fatal("session not removed", e)
	}
	if dirs, e := filepath.Glob(filepath.Join(s.dataDir, ".lumehub-stage-*")); e != nil || len(dirs) != 0 {
		t.Fatal("staging left behind", dirs, e)
	}
	preview, e := s.ItemPreview(t.Context(), "lab", it.ID)
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := jpeg.DecodeConfig(bytes.NewReader(preview))
	if e != nil || cfg.Width != 400 || cfg.Height != 300 {
		t.Fatal(cfg, e)
	}
}
