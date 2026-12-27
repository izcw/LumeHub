package store

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSingleFileRangesAreIsolated(t *testing.T) {
	s := testGallery(t)
	size := int64(uploadSessionChunkDefault + 4)
	id, chunk, err := s.CreateUploadSession("lab", "file.bin", size, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := s.uploadSessionDir(id)
	meta, err := readUploadSessionMeta(dir)
	if err != nil || !meta.ByOffset {
		t.Fatal(meta, err)
	}
	path := uploadBodyPath(dir, meta)
	if err := s.WriteUploadChunk(id, "lab", 1, strings.NewReader("tail")); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteUploadChunk(id, "lab", 0, bytes.NewReader(bytes.Repeat([]byte("x"), int(chunk+1)))); !errors.Is(err, ErrUploadBadChunk) {
		t.Fatal(err)
	}
	if _, _, err = s.CompleteUploadSession(id, "lab", ""); !errors.Is(err, ErrUploadBadChunk) {
		t.Fatal("part without marker", err)
	}
	part := bytes.Repeat([]byte("a"), int(chunk))
	if err = s.WriteUploadChunk(id, "lab", 0, bytes.NewReader(part)); err != nil {
		t.Fatal(err)
	}
	if err = s.WriteCheckedChunk(id, "lab", 1, strings.NewReader("oops"), "invalid"); !errors.Is(err, ErrUploadHashMismatch) {
		t.Fatal(err)
	}
	// Get the identity from the open handle. On Windows os.Stat can defer
	// resolving the file ID until after the source path has been renamed.
	input, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := input.Stat()
	input.Close()
	if err != nil || info.Size() != size || fileBytes(chunkPartPath(dir, 0)) != sha256.Size {
		t.Fatal("unexpected storage layout", info, err)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw[chunk:]) != "tail" {
		t.Fatal("neighbor overwritten", err)
	}
	// Corruption after receipt invalidates only the affected part.
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt([]byte("!"), chunk-1)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.CompleteUploadSession(id, "lab", ""); !errors.Is(err, ErrUploadBadChunk) {
		t.Fatal(err)
	}
	s = New(s.DataDir())
	status, err := s.UploadSessionGetStatus(id, "lab")
	if err != nil || len(status.Received) != 1 || status.Received[0] != 1 {
		t.Fatal(status, err)
	}
	if err = s.WriteUploadChunk(id, "lab", 0, bytes.NewReader(part)); err != nil {
		t.Fatal(err)
	}
	if err = s.WriteUploadChunk(id, "lab", 1, strings.NewReader("done")); err != nil {
		t.Fatal(err)
	}
	item, sum, err := s.CompleteUploadSession(id, "lab", "")
	if err != nil || sum != fmt.Sprintf("%x", sha256.Sum256(append(part, "done"...))) {
		t.Fatal(err, sum)
	}
	output, err := os.Stat(filepath.Join(s.DataDir(), "resource", "lab", item.Filename))
	if err != nil || !os.SameFile(info, output) {
		t.Fatal("the existing payload was not reused", err)
	}
}

func TestCompleteChecksOrderedClientDigests(t *testing.T) {
	s := testGallery(t)
	id, _, err := s.CreateUploadSession("lab", "album.bin", 8, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := s.uploadSessionDir(id)
	meta, err := readUploadSessionMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	meta.ChunkSize = 4
	if err := writeUploadSessionMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
	put := func(i int, value string) {
		t.Helper()
		if err := s.WriteUploadChunk(id, "lab", i, strings.NewReader(value)); err != nil {
			t.Fatal(err)
		}
	}
	put(1, "BBBB")
	put(0, "AAAA")
	st, err := s.UploadSessionGetStatus(id, "lab")
	if err != nil || !st.CanVerifyParts {
		t.Fatal(err, st)
	}
	hash := func(value string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(value))) }
	ordered := hash(hash("AAAA") + hash("BBBB"))
	for _, wrong := range []string{"bad", hash(hash("BBBB") + hash("AAAA"))} {
		if _, _, err := s.CompleteVerifiedUpload(id, "lab", "", wrong); !errors.Is(err, ErrUploadHashMismatch) {
			t.Fatal("accepted invalid hash list", err)
		}
	}
	if _, _, err := s.CompleteVerifiedUpload(id, "lab", hash("AAAABBBB"), ordered); !errors.Is(err, ErrUploadHashMismatch) {
		t.Fatal("ambiguous checksum request", err)
	}
	// A second selection writes a valid, but different, chunk.
	put(1, "CCCC")
	if _, _, err := s.CompleteVerifiedUpload(id, "lab", "", ordered); !errors.Is(err, ErrUploadHashMismatch) {
		t.Fatal("mixed versions", err)
	}
	put(1, "BBBB")
	item, sum, err := s.CompleteVerifiedUpload(id, "lab", "", ordered)
	if err != nil || sum != "" {
		t.Fatal(err, sum)
	}
	got, err := os.ReadFile(filepath.Join(s.DataDir(), "resource", "lab", item.Filename))
	if err != nil || string(got) != "AAAABBBB" {
		t.Fatal(err, string(got))
	}
}

func TestOneRepairPassForAllDamagedChunks(t *testing.T) {
	for _, live := range []bool{false, true} {
		t.Run(fmt.Sprintf("live=%t", live), func(t *testing.T) {
			s := testGallery(t)
			req := UploadRequest{Filename: "picture.bin", Size: 12}
			if live {
				req.Motion, req.MotionSize = "picture.mov", 5
			}
			id, _, err := s.StartUpload("lab", req, UploadIdentity{})
			if err != nil {
				t.Fatal(err)
			}
			dir := s.uploadSessionDir(id)
			meta, err := readUploadSessionMeta(dir)
			if err != nil {
				t.Fatal(err)
			}
			meta.ChunkSize = 4
			if err = writeUploadSessionMeta(dir, meta); err != nil {
				t.Fatal(err)
			}
			const payload = "abcdefghijkl"
			put := func(i int) {
				t.Helper()
				if err := s.WriteUploadChunk(id, "lab", i, strings.NewReader(payload[i*4:i*4+4])); err != nil {
					t.Fatal(err)
				}
			}
			for i := range 3 {
				put(i)
			}
			for _, i := range []int{0, 2} {
				path, offset := uploadBodyPath(dir, meta), int64(i*4)
				if live {
					path, offset = chunkPartPath(dir, i), sha256.Size
				}
				f, err := os.OpenFile(path, os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				_, err = f.WriteAt([]byte("!"), offset)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			if _, _, err = s.CompleteUploadSession(id, "lab", ""); !errors.Is(err, ErrUploadBadChunk) {
				t.Fatal(err)
			}
			status, err := s.UploadSessionGetStatus(id, "lab")
			if err != nil || len(status.Received) != 1 || status.Received[0] != 1 {
				t.Fatal(status, err)
			}
			put(0)
			put(2)
			_, sum, err := s.CompleteUploadSession(id, "lab", "")
			if err != nil || sum != fmt.Sprintf("%x", sha256.Sum256([]byte(payload))) {
				t.Fatal(err, sum)
			}
		})
	}
}

func TestRangePublicationRollback(t *testing.T) {
	s := testGallery(t)
	id, _, err := s.CreateUploadSession("lab", "file.bin", 3, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.WriteUploadChunk(id, "lab", 0, strings.NewReader("abc")); err != nil {
		t.Fatal(err)
	}
	stage, err := s.stage()
	if err != nil {
		t.Fatal(err)
	}
	defer stage.close()
	stage.sessionDir = s.uploadSessionDir(id)
	meta, err := readUploadSessionMeta(stage.sessionDir)
	if err != nil {
		t.Fatal(err)
	}
	if err = stage.install(uploadBodyPath(stage.sessionDir, meta), s.DataDir(), "interrupted.bin", false); err != nil {
		t.Fatal(err)
	}
	stage.rollback()
	if _, _, err := s.CompleteUploadSession(id, "lab", ""); err != nil {
		t.Fatal("verified bytes lost during rollback", err)
	}
}

func TestGalleryUsageAndRecycleRecovery(t *testing.T) {
	s := testGallery(t)
	checkUsage := func() {
		t.Helper()
		status, err := s.StorageStatus()
		measured, e := treeBytes(filepath.Join(s.DataDir(), "resource"), "")
		if e != nil || err != nil || measured != status.UsedBytes {
			t.Fatal("storage drift", e, err, measured, status)
		}
	}
	item, err := s.SaveUploadedFile("lab", "photo.png", testPhoto(t, 320, 200))
	if err != nil {
		t.Fatal(err)
	}
	checkUsage()
	for _, input := range []PatchCategoryItemInput{
		{File: testPhoto(t, 120, 100), Filename: "edit.png", SaveAsEdited: true},
		{File: testPhoto(t, 210, 340), Filename: "new.png", SaveAsEdited: true},
		{SetTitle: true, Title: "a longer title"},
		{RevertEdited: true},
		{File: testPhoto(t, 96, 82), Filename: "other.png", ReplaceOriginal: true},
	} {
		if _, err = s.PatchCategoryItem("lab", item.ID, input); err != nil {
			t.Fatal(err)
		}
		checkUsage()
	}
	if err := s.MoveCategoryItemToTrash("lab", item.ID); err != nil {
		t.Fatal(err)
	}
	checkUsage()
	if _, ok := s.TrashedItem("lab", item.ID); !ok {
		t.Fatal("absent from recovery list")
	}
	// Simulate a temporarily unavailable destination folder. The only
	// metadata for the trashed asset must survive a failed restoration.
	root := filepath.Join(s.DataDir(), "resource", "lab")
	if err := os.Rename(root, root+".unavailable"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RestoreTrashItem("lab", item.ID); err == nil {
		t.Fatal("restore with missing destination succeeded")
	}
	if _, ok := New(s.DataDir()).TrashedItem("lab", item.ID); !ok {
		t.Fatal("lost record after failed restore")
	}
	if err := os.Rename(root+".unavailable", root); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RestoreTrashItem("lab", item.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.TrashedItem("lab", item.ID); ok {
		t.Fatal("restored item still in recovery cache")
	}
	checkUsage()
}
