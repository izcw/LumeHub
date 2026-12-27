package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"lumehub/internal/model"
)

const (
	uploadSessionChunkDefault = 4 << 20
	uploadSessionMaxChunk     = 16 << 20
	uploadSessionStale        = 36 * time.Hour
)

var (
	ErrUploadBadChunk     = errors.New("invalid chunk")
	ErrUploadHashMismatch = errors.New("sha256 mismatch")
	ErrUploadFinalizing   = errors.New("upload finalization in progress")
)

// The route supplies ItemID. A replacement is bound to one version and
// save mode for its entire lifetime, including after a server restart.
type UploadTarget struct {
	ItemID            string `json:"itemId"`
	ExpectedUpdatedAt string `json:"expectedUpdatedAt"`
	SaveMode          string `json:"saveMode"`
}

type uploadSessionMeta struct {
	Target     UploadTarget `json:"target,omitzero"`
	Owner      string       `json:"owner,omitempty"`
	Motion     string       `json:"motion,omitempty"`
	MotionSize int64        `json:"motionSize,omitempty"`
	Checked    bool         `json:"checked,omitempty"`
	ByOffset   bool         `json:"byOffset,omitempty"`
	FolderKey  string       `json:"folderKey"`
	Filename   string       `json:"filename"`
	Size       int64        `json:"size"`
	ChunkSize  int64        `json:"chunkSize"`
	Created    string       `json:"created"`
	FileSHA256 string       `json:"fileSha256,omitempty"`
}

// UploadSessionStatus GET /upload/session/:id 返回。
type UploadSessionStatus struct {
	Target         UploadTarget   `json:"target,omitzero"`
	CanVerifyParts bool           `json:"canVerifyParts,omitempty"`
	Hashes         map[int]string `json:"hashes,omitempty"`
	Motion         string         `json:"motion,omitempty"`
	MotionSize     int64          `json:"motionSize,omitempty"`
	Finalizing     bool           `json:"finalizing,omitempty"`
	Verified       int64          `json:"verifiedBytes,omitempty"`
	Filename       string         `json:"filename"`
	Size           int64          `json:"size"`
	ChunkSize      int64          `json:"chunkSize"`
	TotalChunks    int            `json:"totalChunks"`
	Received       []int          `json:"received"`
}

func uploadSessionsRoot(dataDir string) string {
	return filepath.Join(dataDir, "upload_sessions")
}

func (s *Store) uploadSessionDir(sessionID string) string {
	return filepath.Join(uploadSessionsRoot(s.dataDir), sessionID)
}

func readUploadSessionMeta(sessionDir string) (*uploadSessionMeta, error) {
	raw, err := os.ReadFile(filepath.Join(sessionDir, "meta.json"))
	if err != nil {
		return nil, err
	}
	var m uploadSessionMeta
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func writeUploadSessionMeta(sessionDir string, m *uploadSessionMeta) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(sessionDir, "meta.json"), raw, 0o644)
}

func uploadNumChunks(total, chunkSize int64) int {
	if chunkSize <= 0 || total <= 0 {
		return 0
	}
	return int(1 + (total-1)/chunkSize)
}

func uploadChunkExpectedSize(total, chunkSize int64, index, nChunks int) int64 {
	if index < 0 || index >= nChunks {
		return -1
	}
	if index == nChunks-1 {
		if r := total % chunkSize; r != 0 {
			return r
		}
		return chunkSize
	}
	return chunkSize
}

func chunkPartPath(sessionDir string, index int) string {
	return filepath.Join(sessionDir, fmt.Sprintf("%d.part", index))
}

func (s *Store) CreateUploadSession(folder, filename string, size int64, sha string) (string, int64, error) {
	return s.StartUpload(folder, UploadRequest{Filename: filename, Size: size, Sha256: sha}, UploadIdentity{})
}

// Size includes the optional video. Both sides of a Live Photo are committed
// together, even when the still is small and only the video needs chunking.
type UploadRequest struct {
	Target     UploadTarget `json:"-"`
	Filename   string       `json:"filename"`
	Size       int64        `json:"size"`
	Sha256     string       `json:"sha256"`
	Motion     string       `json:"motion"`
	MotionSize int64        `json:"motionSize"`
	Key        string       `json:"key"`
}

func (s *Store) StartUpload(folder string, req UploadRequest, identity UploadIdentity) (string, int64, error) {
	req.Filename = strings.TrimSpace(req.Filename)
	req.Sha256 = strings.ToLower(strings.TrimSpace(req.Sha256))
	if req.Size <= 0 || req.Filename == "" || req.MotionSize < 0 || req.MotionSize >= req.Size ||
		(req.MotionSize == 0) != (req.Motion == "") || (req.Motion != "" && !IsLiveVideoCompanionExt(filepath.Ext(req.Motion))) {
		return "", 0, os.ErrInvalid
	}
	if req.Sha256 != "" {
		if raw, err := hex.DecodeString(req.Sha256); err != nil || len(raw) != sha256.Size {
			return "", 0, os.ErrInvalid
		}
	}
	mode := "session"
	if req.Target != (UploadTarget{}) {
		if req.Target.ItemID == "" || strings.ContainsAny(req.Target.ItemID, "/\\\x00") ||
			(req.Target.SaveMode != "edit" && req.Target.SaveMode != "replace") || req.Motion != "" || identity.Owner == "" {
			return "", 0, os.ErrInvalid
		}
		mode = "replace\x00" + req.Target.ItemID
	}
	id, err := identity.id(folder, mode)
	if err != nil {
		return "", 0, err
	}
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	s.cleanupStaleUploadSessionsUnlocked()
	dir := s.uploadSessionDir(id)
	chunk := int64(uploadSessionChunkDefault)
	switch {
	case req.Size >= 2<<30:
		chunk = uploadSessionMaxChunk
	case req.Size >= 256<<20:
		chunk = 8 << 20
	}
	chunk = min(chunk, req.Size)
	if identity.Key != "" {
		if prev, e := readUploadSessionMeta(dir); e == nil {
			if prev.Target != req.Target || prev.Owner != identity.Owner || prev.FolderKey != folder || prev.Filename != req.Filename || prev.Size != req.Size ||
				prev.Motion != req.Motion || prev.MotionSize != req.MotionSize || prev.FileSHA256 != req.Sha256 {
				return "", 0, os.ErrInvalid
			}
			return id, prev.ChunkSize, nil
		} else if !errors.Is(e, os.ErrNotExist) {
			return "", 0, e
		}
		if _, e := os.Stat(s.receiptPath(id)); e == nil {
			return id, chunk, nil
		}
	}
	if _, _, ok := s.LookupFolderInCategories(folder); !ok {
		return "", 0, os.ErrNotExist
	}
	delta := req.Size
	if target := req.Target; target.ItemID != "" {
		item, ok := s.ActiveItem(folder, target.ItemID)
		if !ok {
			return "", 0, os.ErrNotExist
		}
		if target.ExpectedUpdatedAt != item.UpdatedAt {
			return "", 0, ErrItemChanged
		}
		asEdit := target.SaveMode == "edit"
		ext := filepath.Ext(req.Filename)
		if ext == "" || (!strings.EqualFold(ext, filepath.Ext(item.Filename)) &&
			(!asEdit || !strings.EqualFold(ext, filepath.Ext(itemDisplayResourceRel(item))))) {
			return "", 0, os.ErrInvalid
		}
		delta = s.replacementDelta(folder, item, req.Size, asEdit)
	}
	if delta > 0 {
		s.mu.Lock()
		err = s.checkStorageQuotaUnlocked(delta)
		s.mu.Unlock()
		if err != nil {
			return "", 0, err
		}
	}
	if err = os.MkdirAll(uploadSessionsRoot(s.dataDir), 0700); err != nil {
		return "", 0, err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return "", 0, err
	}
	meta := uploadSessionMeta{Target: req.Target, FolderKey: folder, Filename: req.Filename, Size: req.Size, ChunkSize: chunk, Owner: identity.Owner,
		Created: time.Now().UTC().Format(time.RFC3339), FileSHA256: req.Sha256, Motion: req.Motion, MotionSize: req.MotionSize, Checked: true, ByOffset: req.MotionSize == 0}
	if err = writeUploadSessionMeta(dir, &meta); err != nil {
		_ = os.RemoveAll(dir)
		return "", 0, err
	}
	return id, chunk, nil
}

func (s *Store) sessionFor(id, folder string) (*uploadSessionMeta, error) {
	if !validSessionID(id) {
		return nil, os.ErrNotExist
	}
	meta, err := readUploadSessionMeta(s.uploadSessionDir(id))
	if err != nil {
		return nil, err
	}
	if meta.FolderKey != folder {
		return nil, os.ErrNotExist
	}
	if meta.Size <= 0 || meta.ChunkSize <= 0 || meta.ChunkSize > uploadSessionMaxChunk || (meta.ByOffset && meta.MotionSize != 0) {
		return nil, os.ErrInvalid
	}
	return meta, nil
}

// The digest and payload are published with one rename. Sessions begun before
// this change have bare parts and are read using their previous layout.
func openPart(dir string, meta *uploadSessionMeta, index int) (*os.File, []byte, error) {
	want := uploadChunkExpectedSize(meta.Size, meta.ChunkSize, index, uploadNumChunks(meta.Size, meta.ChunkSize))
	if want <= 0 {
		return nil, nil, ErrUploadBadChunk
	}
	f, err := os.Open(chunkPartPath(dir, index))
	if err != nil {
		return nil, nil, err
	}
	var digest []byte
	if meta.Checked {
		digest = make([]byte, sha256.Size)
		want += sha256.Size
		if _, err = io.ReadFull(f, digest); err != nil {
			f.Close()
			return nil, nil, ErrUploadBadChunk
		}
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() != want {
		f.Close()
		return nil, nil, ErrUploadBadChunk
	}
	return f, digest, nil
}

func (s *Store) UploadSessionGetStatus(id, folder string) (UploadSessionStatus, error) {
	s.sessMu.Lock()
	meta, err := s.sessionFor(id, folder)
	busy := s.finalizing[id]
	s.sessMu.Unlock()
	if err != nil {
		return UploadSessionStatus{}, err
	}
	dir := s.uploadSessionDir(id)
	st := UploadSessionStatus{Target: meta.Target, Filename: meta.Filename, Size: meta.Size, ChunkSize: meta.ChunkSize, TotalChunks: uploadNumChunks(meta.Size, meta.ChunkSize),
		Received: []int{}, Hashes: make(map[int]string), Motion: meta.Motion, MotionSize: meta.MotionSize, Finalizing: busy != nil,
		CanVerifyParts: meta.ByOffset && meta.Checked && meta.FileSHA256 == ""}
	if busy != nil {
		// Progress queries during verification should be constant time.
		st.Verified = busy.Load()
		return st, nil
	}
	// Reject a stale resume before requesting any more file data. Still
	// allow explicit deletion, and re-check the version under the write lock.
	if target := meta.Target; target.ItemID != "" {
		item, ok := s.ActiveItem(folder, target.ItemID)
		if !ok {
			return UploadSessionStatus{}, ErrUploadRetired
		}
		if item.UpdatedAt != target.ExpectedUpdatedAt {
			return UploadSessionStatus{}, ErrItemChanged
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return UploadSessionStatus{}, err
	}
	var available int64
	if meta.ByOffset {
		available = fileBytes(uploadBodyPath(dir, meta))
	}
	// Work proportional to uploaded parts rather than the declared file size.
	for _, entry := range entries {
		indexText, part := strings.CutSuffix(entry.Name(), ".part")
		if !part {
			continue
		}
		i, e := strconv.Atoi(indexText)
		if e != nil || i < 0 || i >= st.TotalChunks {
			continue
		}
		var digest []byte
		if meta.ByOffset {
			length := uploadChunkExpectedSize(meta.Size, meta.ChunkSize, i, st.TotalChunks)
			if available < int64(i)*meta.ChunkSize+length {
				continue
			}
			digest, e = os.ReadFile(chunkPartPath(dir, i))
			if e != nil || len(digest) != sha256.Size {
				continue
			}
		} else {
			var f *os.File
			f, digest, e = openPart(dir, meta, i)
			if e != nil {
				continue
			}
			f.Close()
		}
		st.Received = append(st.Received, i)
		if digest != nil {
			st.Hashes[i] = hex.EncodeToString(digest)
		}
	}
	sort.Ints(st.Received)
	now := time.Now()
	_ = os.Chtimes(dir, now, now)
	return st, nil
}

func (s *Store) WriteUploadChunk(id, folder string, index int, r io.Reader) error {
	return s.WriteCheckedChunk(id, folder, index, r, "")
}

func (s *Store) WriteCheckedChunk(id, folder string, index int, r io.Reader, expected string) error {
	// Reserve only this part. Never wait for a slow client while holding a
	// store-wide lock. Complete/delete reject a session with unfinished parts.
	s.sessMu.Lock()
	meta, err := s.sessionFor(id, folder)
	if err != nil {
		s.sessMu.Unlock()
		return err
	}
	if s.finalizing[id] != nil || s.writers[id][index] {
		s.sessMu.Unlock()
		return ErrUploadFinalizing
	}
	want := uploadChunkExpectedSize(meta.Size, meta.ChunkSize, index, uploadNumChunks(meta.Size, meta.ChunkSize))
	if want <= 0 {
		s.sessMu.Unlock()
		return ErrUploadBadChunk
	}
	if s.writers == nil {
		s.writers = make(map[string]map[int]bool)
	}
	if s.writers[id] == nil {
		s.writers[id] = make(map[int]bool)
	}
	s.writers[id][index] = true
	s.sessMu.Unlock()
	defer func() {
		s.sessMu.Lock()
		delete(s.writers[id], index)
		if len(s.writers[id]) == 0 {
			delete(s.writers, id)
		}
		s.sessMu.Unlock()
	}()
	dir := s.uploadSessionDir(id)
	if meta.ByOffset {
		return writeUploadRange(dir, meta, index, want, r, expected)
	}
	f, err := os.CreateTemp(dir, fmt.Sprintf("c-%d-*.tmp", index))
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if meta.Checked {
		if _, err = f.Seek(sha256.Size, io.SeekStart); err != nil {
			return err
		}
	}
	digest, err := acceptUploadPart(f, r, want, expected)
	if err != nil {
		return err
	}
	if meta.Checked {
		if _, err = f.WriteAt(digest, 0); err != nil {
			return err
		}
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), chunkPartPath(dir, index))
}

func mergeSessionChunks(dir string, meta *uploadSessionMeta, mainPath, motionPath string, verified *atomic.Int64) (string, error) {
	out, err := os.OpenFile(mainPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if err != nil {
		return "", err
	}
	defer out.Close()
	var motion *os.File
	if meta.MotionSize != 0 {
		motion, err = os.OpenFile(motionPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
		if err != nil {
			return "", err
		}
		defer motion.Close()
	}
	sum := sha256.New()
	buf := make([]byte, 256<<10)
	var bad error
	remainMain := meta.Size - meta.MotionSize
	n := uploadNumChunks(meta.Size, meta.ChunkSize)
	for i := 0; i < n; i++ {
		in, digest, err := openPart(dir, meta, i)
		if err != nil {
			return "", fmt.Errorf("%w %d", ErrUploadBadChunk, i)
		}
		want := uploadChunkExpectedSize(meta.Size, meta.ChunkSize, i, n)
		mainBytes := min(want, remainMain)
		part := sha256.New()
		read := io.TeeReader(in, io.MultiWriter(sum, part))
		written, err := io.CopyBuffer(out, io.LimitReader(read, mainBytes), buf)
		if err == nil && written == mainBytes && want > mainBytes && motion != nil {
			var k int64
			k, err = io.CopyBuffer(motion, read, buf)
			written += k
		}
		in.Close()
		if err != nil {
			return "", err
		}
		remainMain -= mainBytes
		if written != want || (digest != nil && !bytes.Equal(digest, part.Sum(nil))) {
			if err := os.Remove(chunkPartPath(dir, i)); err != nil {
				return "", err
			}
			if bad == nil {
				bad = fmt.Errorf("%w %d", ErrUploadBadChunk, i)
			}
			continue
		}
		verified.Add(want)
	}
	if bad != nil {
		return "", bad
	}
	if err = out.Close(); err != nil {
		return "", err
	}
	if motion != nil {
		if err = motion.Close(); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func (s *Store) CompleteUploadSession(id, folder, clientSHA string) (model.Item, string, error) {
	return s.CompleteVerifiedUpload(id, folder, clientSHA, "")
}

// CompleteVerifiedUpload accepts either a whole-file digest or SHA-256 of
// the concatenated lowercase hex digests of all chunks in ascending order.
// A parts digest is never reported to an API client as the file's SHA-256.
func (s *Store) CompleteVerifiedUpload(id, folder, clientSHA, partsSHA string) (model.Item, string, error) {
	return s.FinishUpload(id, folder, clientSHA, partsSHA, UploadTarget{}, nil)
}

// Metadata can be corrected on retry without re-uploading the file. The
// target, version and overwrite choice cannot change at commit time.
type UploadEditFields struct {
	LinkName string    `json:"linkName,omitempty"`
	Title    *string   `json:"title,omitempty"`
	Tags     *[]string `json:"tags,omitempty"`
}

func (s *Store) FinishUpload(id, folder, clientSHA, partsSHA string, target UploadTarget, fields *UploadEditFields) (model.Item, string, error) {
	partsSHA = strings.ToLower(strings.TrimSpace(partsSHA))
	s.sessMu.Lock()
	meta, err := s.sessionFor(id, folder)
	if err != nil {
		s.sessMu.Unlock()
		return model.Item{}, "", err
	}
	if meta.Target != target || (target.ItemID == "") != (fields == nil) {
		s.sessMu.Unlock()
		return model.Item{}, "", os.ErrInvalid
	}
	if partsSHA != "" {
		digest, decodeErr := hex.DecodeString(partsSHA)
		if decodeErr != nil || len(digest) != sha256.Size || clientSHA != "" || meta.FileSHA256 != "" || !meta.ByOffset || !meta.Checked {
			s.sessMu.Unlock()
			return model.Item{}, "", ErrUploadHashMismatch
		}
	}
	if s.finalizing[id] != nil || len(s.writers[id]) > 0 {
		s.sessMu.Unlock()
		return model.Item{}, "", ErrUploadFinalizing
	}
	if _, err := os.Stat(s.receiptPath(id)); err == nil {
		s.sessMu.Unlock()
		return model.Item{}, "", os.ErrNotExist
	} else if !errors.Is(err, os.ErrNotExist) {
		s.sessMu.Unlock()
		return model.Item{}, "", err
	}
	verified := s.startFinalizing(id)
	s.sessMu.Unlock()
	defer s.finishFinalizing(id)
	stage, err := s.stage()
	if err != nil {
		return model.Item{}, "", err
	}
	defer stage.close()
	stage.sessionDir = s.uploadSessionDir(id)
	source := filepath.Join(stage.dir, "asset"+assetExtension(meta.Filename))
	motion := ""
	if meta.MotionSize != 0 {
		motion = filepath.Join(stage.dir, "motion"+assetExtension(meta.Motion))
	}
	var sum string
	if meta.ByOffset {
		source = uploadBodyPath(stage.sessionDir, meta)
		sum, err = verifyUploadRanges(stage.sessionDir, meta, verified, partsSHA)
	} else {
		sum, err = mergeSessionChunks(stage.sessionDir, meta, source, motion, verified)
	}
	if err != nil {
		return model.Item{}, "", err
	}
	for _, hash := range []string{meta.FileSHA256, clientSHA} {
		if want := strings.TrimSpace(hash); want != "" && !strings.EqualFold(sum, want) {
			return model.Item{}, "", ErrUploadHashMismatch
		}
	}
	verified.Store(meta.Size)
	stage.receiptID = id
	stage.receipt = uploadReceipt{Folder: folder, Owner: meta.Owner, Sum: sum, PartsSum: partsSHA, Target: target}
	var item model.Item
	if fields != nil {
		in := PatchCategoryItemInput{
			Filename: meta.Filename, ExpectedUpdatedAt: &target.ExpectedUpdatedAt,
			SaveAsEdited: target.SaveMode == "edit", ReplaceOriginal: target.SaveMode == "replace",
			SetLinkName: strings.TrimSpace(fields.LinkName) != "", LinkName: fields.LinkName,
		}
		if fields.Title != nil {
			in.SetTitle, in.Title = true, *fields.Title
		}
		if fields.Tags != nil {
			in.HasTags, in.Tags = true, *fields.Tags
		}
		thumb := stage.thumbnail(source, meta.Size)
		item, err = s.applyStagedItemPatch(folder, target.ItemID, in, stage, source, meta.Size, thumb, "")
	} else {
		item, err = s.saveStagedUpload(folder, stage, source, meta.Size-meta.MotionSize, motion, meta.MotionSize)
	}
	if err != nil {
		return model.Item{}, "", err
	}
	return item, sum, nil
}

func (s *Store) DeleteUploadSession(id, folder string) error {
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	if s.finalizing[id] != nil || len(s.writers[id]) > 0 {
		return ErrUploadFinalizing
	}
	if _, err := s.sessionFor(id, folder); err != nil {
		return err
	}
	return os.RemoveAll(s.uploadSessionDir(id))
}
