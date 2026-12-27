package store

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReplacementResumesAndReusesVerifiedFile(t *testing.T) {
	s := testGallery(t)
	item, err := s.SaveUploadedFile("lab", "original.bin", strings.NewReader("original"))
	if err != nil {
		t.Fatal(err)
	}
	target := UploadTarget{ItemID: item.ID, ExpectedUpdatedAt: item.UpdatedAt, SaveMode: "edit"}
	first := bytes.Repeat([]byte("a"), uploadSessionChunkDefault)
	body := append(first, "tail"...)
	req := UploadRequest{Filename: "new.bin", Size: int64(len(body)), Target: target}
	identity := UploadIdentity{Owner: "fixture", Key: strings.Repeat("a", 32)}
	id, chunk, err := s.StartUpload("lab", req, identity)
	if err != nil || chunk != int64(len(first)) {
		t.Fatal(chunk, err)
	}
	if err = s.WriteUploadChunk(id, "lab", 0, bytes.NewReader(first)); err != nil {
		t.Fatal(err)
	}
	s = New(s.DataDir())
	if same, _, err := s.StartUpload("lab", req, identity); err != nil || same != id {
		t.Fatal("resume", same, err)
	}
	if st, err := s.UploadSessionGetStatus(id, "lab"); err != nil || st.Target != target || !slices.Equal(st.Received, []int{0}) {
		t.Fatal("resume state", st, err)
	}
	// Neither retargeting a session nor passing it to the new-upload path is allowed.
	altered := req
	altered.Target.SaveMode = "replace"
	if _, _, err := s.StartUpload("lab", altered, identity); !errors.Is(err, os.ErrInvalid) {
		t.Fatal(err)
	}
	if _, _, err := s.FinishUpload(id, "lab", "", "", altered.Target, &UploadEditFields{}); !errors.Is(err, os.ErrInvalid) {
		t.Fatal(err)
	}
	if _, _, err := s.CompleteVerifiedUpload(id, "lab", "", ""); !errors.Is(err, os.ErrInvalid) {
		t.Fatal(err)
	}
	if _, _, err := s.FinishUpload(id, "lab", "", "", target, &UploadEditFields{}); !errors.Is(err, ErrUploadBadChunk) {
		t.Fatal(err)
	}
	if err = s.WriteCheckedChunk(id, "lab", 1, strings.NewReader("oops"), "bad"); !errors.Is(err, ErrUploadHashMismatch) {
		t.Fatal(err)
	}
	if err = s.WriteUploadChunk(id, "lab", 1, strings.NewReader("tail")); err != nil {
		t.Fatal(err)
	}
	src, err := os.Open(filepath.Join(s.uploadSessionDir(id), "asset.bin"))
	if err != nil {
		t.Fatal(err)
	}
	before, err := src.Stat()
	src.Close()
	if err != nil {
		t.Fatal(err)
	}

	// A failed receipt publication happens after installing the file.
	// It must roll back both the resource and the resumable payload.
	if err := os.WriteFile(s.receiptDir(), []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.FinishUpload(id, "lab", "", "", target, &UploadEditFields{}); err == nil {
		t.Fatal("expected commit failure")
	}
	if err := os.Remove(s.receiptDir()); err != nil {
		t.Fatal(err)
	}
	if current, ok := s.ActiveItem("lab", item.ID); !ok || current.UpdatedAt != item.UpdatedAt || current.UseEdited {
		t.Fatal(current)
	}
	if st, err := s.UploadSessionGetStatus(id, "lab"); err != nil || !slices.Equal(st.Received, []int{0, 1}) {
		t.Fatal(st, err)
	}
	if _, _, err := s.FinishUpload(id, "lab", "", "", target, &UploadEditFields{LinkName: "system.bin"}); !errors.Is(err, os.ErrExist) {
		t.Fatal("conflict", err)
	}

	title, tags := " Replacement ", []string{"sample", "SAMPLE", ""}
	fields := &UploadEditFields{Title: &title, Tags: &tags, LinkName: "v2.final.bin"}
	digest := fmt.Sprintf("%x", sha256.Sum256(body))
	edited, sum, err := s.FinishUpload(id, "lab", digest, "", target, fields)
	if err != nil || sum != digest || !edited.UseEdited || edited.ID != item.ID || edited.Title != "Replacement" ||
		!slices.Equal(edited.Tags, []string{"sample"}) || edited.LinkName != "v2.final.bin" {
		t.Fatal(edited, sum, err)
	}
	root := filepath.Join(s.DataDir(), "resource", "lab")
	after, err := os.Stat(filepath.Join(root, edited.EditedFilename))
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("large payload was copied", err)
	}
	if raw, err := os.ReadFile(filepath.Join(root, item.Filename)); err != nil || string(raw) != "original" {
		t.Fatal("original changed", err)
	}
	if _, err := os.Stat(s.uploadSessionDir(id)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	s = New(s.DataDir())
	if done, _, err := s.UploadStateFor(id, "lab", identity.Owner, item.ID); err != nil || done.UpdatedAt != edited.UpdatedAt {
		t.Fatal(done, err)
	}
	if _, _, err := s.UploadState(id, "lab", identity.Owner); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("replacement receipt visible to new uploads", err)
	}
	if items, err := s.ReadItems("lab"); err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	restored, err := s.PatchCategoryItem("lab", item.ID, PatchCategoryItemInput{RevertEdited: true, ExpectedUpdatedAt: &edited.UpdatedAt})
	if err != nil || restored.UseEdited {
		t.Fatal(restored, err)
	}
	if _, _, err := s.UploadStateFor(id, "lab", identity.Owner, item.ID); !errors.Is(err, ErrItemChanged) {
		t.Fatal("receipt must not replay another revision", err)
	}
}

func TestReplacementQuotaAndVersionConflicts(t *testing.T) {
	s := testGallery(t)
	item, err := s.SaveUploadedFile("lab", "old.bin", bytes.NewReader(make([]byte, 8192)))
	if err != nil {
		t.Fatal(err)
	}
	edited, err := s.PatchCategoryItem("lab", item.ID, PatchCategoryItemInput{Filename: "file.bin", File: strings.NewReader("previous"), SaveAsEdited: true})
	if err != nil {
		t.Fatal(err)
	}
	used, err := s.RecalculateStorageUsed()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchStorageQuota(used + 1024); err != nil {
		t.Fatal(err)
	}
	target := UploadTarget{ItemID: item.ID, ExpectedUpdatedAt: edited.UpdatedAt, SaveMode: "replace"}
	data := bytes.Repeat([]byte("n"), 8704)
	req := UploadRequest{Filename: "new.bin", Size: int64(len(data)), Target: target}
	ident := UploadIdentity{Owner: "test"}
	asEdit := req
	asEdit.Target.SaveMode = "edit"
	if _, _, err = s.StartUpload("lab", asEdit, ident); !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatal("expected quota failure", err)
	}
	id, _, err := s.StartUpload("lab", req, ident)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.WriteUploadChunk(id, "lab", 0, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	replaced, _, err := s.FinishUpload(id, "lab", "", "", target, &UploadEditFields{})
	if err != nil || replaced.UseEdited || replaced.EditedFilename != "" || replaced.FileSize != int64(len(data)) || replaced.LinkName != item.LinkName {
		t.Fatal(replaced, err)
	}
	if _, err = os.Stat(filepath.Join(s.DataDir(), "resource", "lab", edited.EditedFilename)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("left stale edit", err)
	}
	if _, _, err = s.StartUpload("lab", req, ident); !errors.Is(err, ErrItemChanged) {
		t.Fatal("stale version", err)
	}
	req.Target.ExpectedUpdatedAt = replaced.UpdatedAt
	id, _, err = s.StartUpload("lab", req, ident)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.WriteUploadChunk(id, "lab", 0, bytes.NewReader(make([]byte, len(data)))); err != nil {
		t.Fatal(err)
	}
	updated, err := s.PatchCategoryItem("lab", item.ID, PatchCategoryItemInput{SetTitle: true, Title: "newer"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.UploadSessionGetStatus(id, "lab"); !errors.Is(err, ErrItemChanged) {
		t.Fatal("stale status allowed more uploads", err)
	}
	if _, _, err = s.FinishUpload(id, "lab", "", "", req.Target, &UploadEditFields{}); !errors.Is(err, ErrItemChanged) {
		t.Fatal(err)
	}
	current, src, err := s.OpenItemForEdit("lab", item.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(src)
	src.Close()
	if err != nil || !bytes.Equal(got, data) || current.UpdatedAt != updated.UpdatedAt {
		t.Fatal("stale upload changed the file", err)
	}
	if err = s.MoveCategoryItemToTrash("lab", item.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.FinishUpload(id, "lab", "", "", req.Target, &UploadEditFields{}); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("resurrected deleted item", err)
	}
	if err = s.DeleteUploadSession(id, "lab"); err != nil {
		t.Fatal(err)
	}
	if items, err := s.ReadItems("lab"); err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
}

func TestReplacementThumbnailCountsTowardsQuota(t *testing.T) {
	s := testGallery(t)
	item, err := s.SaveUploadedFile("lab", "small.png", testPhoto(t, 40, 50))
	if err != nil {
		t.Fatal(err)
	}
	photo := testPhoto(t, 85, 72)
	used, err := s.RecalculateStorageUsed()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchStorageQuota(used + photo.Size()); err != nil {
		t.Fatal(err)
	}
	target := UploadTarget{ItemID: item.ID, ExpectedUpdatedAt: item.UpdatedAt, SaveMode: "edit"}
	id, _, err := s.StartUpload("lab", UploadRequest{Filename: "edit.png", Size: photo.Size(), Target: target}, UploadIdentity{Owner: "editor"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.WriteUploadChunk(id, "lab", 0, photo); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.FinishUpload(id, "lab", "", "", target, &UploadEditFields{}); !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatal("generated thumbnail was not counted", err)
	}
	if current, ok := s.ActiveItem("lab", item.ID); !ok || current.UpdatedAt != item.UpdatedAt {
		t.Fatal("unexpected change", current)
	}
	if _, err = s.PatchStorageQuota(used + photo.Size() + 4096); err != nil {
		t.Fatal(err)
	}
	edited, _, err := s.FinishUpload(id, "lab", "", "", target, &UploadEditFields{})
	if err != nil || edited.OriginalThumbnail != item.Thumbnail || !strings.HasPrefix(edited.Thumbnail, "thumb/edited/") {
		t.Fatal(edited, err)
	}
	if _, err = os.Stat(filepath.Join(s.DataDir(), "resource", "lab", item.Thumbnail)); err != nil {
		t.Fatal(err)
	}
}
