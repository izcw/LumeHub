package store

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type waitingReader struct {
	started chan struct{}
	wait    chan struct{}
	io.Reader
}

func (r *waitingReader) Read(buf []byte) (int, error) {
	if r.started != nil {
		close(r.started)
		r.started = nil
		<-r.wait
	}
	return r.Reader.Read(buf)
}

func TestParallelUploadAndResume(t *testing.T) {
	s := testGallery(t)
	first := bytes.Repeat([]byte("A"), uploadSessionChunkDefault)
	tail := []byte("tail")
	identity := UploadIdentity{Owner: "admin", Key: strings.Repeat("a", 32)}
	req := UploadRequest{Filename: "first.bin", Size: int64(len(first) + len(tail))}
	id, n, err := s.StartUpload("lab", req, identity)
	if err != nil || n != uploadSessionChunkDefault {
		t.Fatal(err, n)
	}
	other, _, err := s.CreateUploadSession("lab", "other.bin", 2, "")
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- s.WriteUploadChunk(id, "lab", 0, &waitingReader{started, release, bytes.NewReader(first)})
	}()
	<-started
	progress := make(chan error, 1)
	go func() {
		if e := s.WriteUploadChunk(other, "lab", 0, strings.NewReader("ok")); e != nil {
			progress <- e
			return
		}
		progress <- s.WriteUploadChunk(id, "lab", 1, bytes.NewReader(tail))
	}()
	select {
	case err := <-progress:
		if err != nil {
			close(release)
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("one slow request blocked unrelated parts")
	}
	if err = s.DeleteUploadSession(id, "lab"); !errors.Is(err, ErrUploadFinalizing) {
		t.Fatal("racing cancellation", err)
	}
	if _, _, err = s.CompleteUploadSession(id, "lab", ""); !errors.Is(err, ErrUploadFinalizing) {
		t.Fatal("partial publish", err)
	}
	if err = s.WriteUploadChunk(id, "lab", 0, bytes.NewReader(first)); !errors.Is(err, ErrUploadFinalizing) {
		t.Fatal("duplicate writer", err)
	}
	st, err := s.UploadSessionGetStatus(id, "lab")
	if err != nil || len(st.Received) != 1 || st.Received[0] != 1 {
		t.Fatal(st, err)
	}
	close(release)
	if err = <-result; err != nil {
		t.Fatal(err)
	}
	s = New(s.DataDir())
	if _, _, e := s.UploadState(id, "lab", "other"); !errors.Is(e, os.ErrNotExist) {
		t.Fatalf("shared with other user: %v", e)
	}
	if second, _, e := s.StartUpload("lab", req, identity); e != nil || second != id {
		t.Fatal("create retry", second, e)
	}
	if e := s.WriteCheckedChunk(id, "lab", 1, strings.NewReader("oops"), "bad"); !errors.Is(e, ErrUploadHashMismatch) {
		t.Fatal(e)
	}
	st, err = s.UploadSessionGetStatus(id, "lab")
	if err != nil || len(st.Received) != 2 || st.Hashes[1] != fmt.Sprintf("%x", sha256.Sum256(tail)) {
		t.Fatal(st, err)
	}
	meta, err := readUploadSessionMeta(s.uploadSessionDir(id))
	if err != nil {
		t.Fatal(err)
	}
	item, sum, err := s.CompleteUploadSession(id, "lab", "")
	if err != nil || sum != fmt.Sprintf("%x", sha256.Sum256(append(first, tail...))) {
		t.Fatal(err, sum)
	}
	s = New(s.DataDir())
	old, resumedsum, err := s.UploadState(id, "lab", "admin")
	if err != nil || resumedsum != sum || old.ID != item.ID {
		t.Fatal("lost response", old, err)
	}
	// Simulate an interrupted cleanup on a volume with an open part file.
	if err = os.MkdirAll(s.uploadSessionDir(id), 0700); err != nil {
		t.Fatal(err)
	}
	if err = writeUploadSessionMeta(s.uploadSessionDir(id), meta); err != nil {
		t.Fatal(err)
	}
	if done, _, err := s.UploadState(id, "lab", "admin"); err != nil || done.ID != item.ID {
		t.Fatal("receipt with orphaned parts", done, err)
	}
	if _, _, err = s.CompleteUploadSession(id, "lab", ""); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("tried to replay orphaned parts", err)
	}
	if err = s.MoveCategoryItemToTrash("lab", item.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, e := s.UploadState(id, "lab", "admin"); !errors.Is(e, ErrUploadRetired) {
		t.Fatal("replayed deleted item", e)
	}
}

func TestLiveUploadIntegrityAndCleanup(t *testing.T) {
	s := testGallery(t)
	photo := bytes.Repeat([]byte("x"), uploadSessionChunkDefault-3)
	video := []byte("motion bytes")
	all := append(bytes.Clone(photo), video...)
	req := UploadRequest{Filename: "shot.jpg", Size: int64(len(all)), Motion: "shot.mov", MotionSize: int64(len(video))}
	id, n, e := s.StartUpload("lab", req, UploadIdentity{})
	if e != nil {
		t.Fatal(e)
	}
	for i, part := range [][]byte{all[:n], all[n:]} {
		if err := s.WriteUploadChunk(id, "lab", i, bytes.NewReader(part)); err != nil {
			t.Fatal(err)
		}
	}
	// Damage data but keep the size correct. A retry only needs this part.
	f, err := os.OpenFile(chunkPartPath(s.uploadSessionDir(id), 1), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte("!"), sha256.Size); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, _, e := s.CompleteUploadSession(id, "lab", ""); !errors.Is(e, ErrUploadBadChunk) {
		t.Fatal(e)
	}
	if items, _ := s.ReadItems("lab"); len(items) > 0 {
		t.Fatal("published incomplete pair")
	}
	if st, e := s.UploadSessionGetStatus(id, "lab"); e != nil || len(st.Received) != 1 || st.Received[0] != 0 {
		t.Fatal(e, st)
	}
	if e := s.WriteUploadChunk(id, "lab", 1, bytes.NewReader(all[n:])); e != nil {
		t.Fatal(e)
	}
	it, _, e := s.CompleteUploadSession(id, "lab", "")
	if e != nil {
		t.Fatal(e)
	}
	for name, want := range map[string][]byte{it.Filename: photo, it.RawFilename: video} {
		data, e := os.ReadFile(filepath.Join(s.DataDir(), "resource", "lab", name))
		if e != nil || !bytes.Equal(data, want) {
			t.Fatal(name, e)
		}
	}
	if it.FileSize != int64(len(photo)) || it.GroupID == "" {
		t.Fatal(it)
	}
	if _, e := s.UploadSessionGetStatus("..", "lab"); !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
}

func TestBatchUploadNoDuplicateAndUsage(t *testing.T) {
	s := testGallery(t)
	for i := 0; i < 16; i++ {
		identity := UploadIdentity{Owner: "A", Key: fmt.Sprintf("%032x", i)}
		save := func() string {
			item, e := s.SaveDirectUpload("lab", "x.txt", strings.NewReader("sample text"), "", nil, identity)
			if e != nil {
				t.Fatal(e)
			}
			return item.ID
		}
		if save() != save() {
			t.Fatal("duplicate")
		}
	}
	items, err := s.ReadItems("lab")
	if err != nil || len(items) != 16 {
		t.Fatal(len(items), err)
	}
	st, err := s.StorageStatus()
	measured, e := s.RecalculateStorageUsed()
	if err != nil || e != nil || measured != st.UsedBytes {
		t.Fatal("usage drift", measured, st, err, e)
	}
	items[0].Tags[0] = "changed"
	if again, _ := s.ReadItems("lab"); again[0].Tags[0] == "changed" {
		t.Fatal("mutated cached item")
	}
}
