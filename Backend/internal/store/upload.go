package store

import (
	"crypto/rand"
	"encoding/hex"
	"image"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"lumehub/internal/model"
)

func nextUploadSort(items []model.Item) int {
	maxSort := 0
	for _, it := range items {
		if it.Sort > maxSort {
			maxSort = it.Sort
		}
	}
	if maxSort <= 0 {
		return 10
	}
	return maxSort + 10
}

func makeUniqueLinkName(seed, ext string, used map[string]struct{}) string {
	seed = strings.TrimSpace(seed)
	if seed == "" {
		seed = "asset"
	}
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		ext = ".bin"
	}
	for i := 1; ; i++ {
		suffix := ""
		if i > 1 {
			suffix = "-" + strconv.Itoa(i)
		}
		name := seed + suffix + ext
		if _, exists := used[strings.ToLower(name)]; exists {
			continue
		}
		return name
	}
}

func randomHex(n int) string {
	if n <= 0 {
		return "000000000000"
	}
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}

func newAssetID(now time.Time, used map[string]struct{}) string {
	datePart := now.UTC().Format("20060102")
	for i := 0; i < 100; i++ {
		id := randomHex(6) + "_" + datePart
		if _, exists := used[id]; exists {
			continue
		}
		return id
	}
	return randomHex(8) + "_" + datePart
}

const (
	thumbJpegQualityFine   = 92
	thumbJpegQualityHigh   = 90
	thumbJpegQualityNormal = 88
)

func originalBaseExtLower(originalRel string) string {
	if originalRel == "" {
		return ""
	}
	base := filepath.Base(strings.TrimSpace(filepath.ToSlash(originalRel)))
	return strings.ToLower(filepath.Ext(base))
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// pickThumbnailMaxEdge 按原图分辨率与体量给出缩略长边像素上限（不放大，仅缩小）。
func pickThumbnailMaxEdge(w, h int, rawBytes int64) int {
	if w <= 0 || h <= 0 {
		return 64
	}
	long := w
	if h > long {
		long = h
	}

	var capEdge int
	mb := float64(rawBytes) / (1024 * 1024)
	switch {
	case long >= 5600 || mb >= 16:
		capEdge = 1568
	case long >= 4000 || mb >= 8:
		capEdge = 1344
	case long >= 2800 || mb >= 3:
		capEdge = 1120
	default:
		// 比旧版 640 更清晰，仍为列表友好的体积
		capEdge = 960
	}
	if capEdge > long {
		capEdge = long
	}
	return clampInt(capEdge, 64, 8192)
}

func pickJPEGQuality(longInPx, thumbLongEdgePx int) int {
	if longInPx <= 0 || thumbLongEdgePx <= 0 || thumbLongEdgePx >= longInPx {
		return thumbJpegQualityFine
	}
	r := float64(thumbLongEdgePx) / float64(longInPx)
	switch {
	case r >= 0.72:
		return thumbJpegQualityFine
	case r >= 0.42:
		return thumbJpegQualityHigh
	default:
		return thumbJpegQualityNormal
	}
}

func writeRasterThumbnail(dstPath string, src image.Image, maxEdge int, jpegQuality int) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	return encodeRasterThumbnail(f, src, maxEdge, jpegQuality, strings.EqualFold(filepath.Ext(dstPath), ".png"), 1)
}

func (s *Store) SaveUploadedFile(folderKey string, originalFilename string, src io.Reader) (model.Item, error) {
	return s.SaveUploadedFileWithRaw(folderKey, originalFilename, src, "", nil)
}

func (s *Store) SaveUploadedFileWithRaw(folderKey, originalFilename string, src io.Reader, rawFilename string, raw io.Reader) (model.Item, error) {
	return s.SaveDirectUpload(folderKey, originalFilename, src, rawFilename, raw, UploadIdentity{})
}

func (s *Store) SaveDirectUpload(folderKey, originalFilename string, src io.Reader, rawFilename string, raw io.Reader, identity UploadIdentity) (model.Item, error) {
	if _, _, ok := s.LookupFolderInCategories(folderKey); !ok {
		return model.Item{}, os.ErrNotExist
	}
	stage, err := s.stage()
	if err != nil {
		return model.Item{}, err
	}
	defer stage.close()
	if identity.Key != "" {
		id, err := identity.id(folderKey, "direct")
		if err != nil {
			return model.Item{}, err
		}
		old, err := s.reserveDirectUpload(id, folderKey, identity.Owner)
		if err != nil || old.ID != "" {
			return old, err
		}
		defer s.finishFinalizing(id)
		stage.receiptID = id
		stage.receipt = uploadReceipt{Owner: identity.Owner, Folder: folderKey}
	}
	ext := assetExtension(originalFilename)
	source, size, err := stage.write("asset"+ext, src)
	if err != nil {
		return model.Item{}, err
	}
	if size == 0 {
		return model.Item{}, os.ErrInvalid
	}
	var companion string
	var rawSize int64
	if raw != nil {
		companion, rawSize, err = stage.write("motion"+assetExtension(rawFilename), raw)
		if err != nil {
			return model.Item{}, err
		}
	}
	return s.saveStagedUpload(folderKey, stage, source, size, companion, rawSize)
}

// Uploads and merged sessions share the same preparation, publication and
// rollback path. The original is moved into the gallery only after validation.
func (s *Store) saveStagedUpload(folderKey string, stage *stagedFiles, source string, size int64, companion string, rawSize int64) (model.Item, error) {
	ext := filepath.Ext(source)
	thumb := stage.thumbnail(source, size)

	// Lock order matches CreateUploadSession. Merging and decoding above
	// do not hold either lock.
	if stage.sessionDir != "" || stage.receiptID != "" {
		s.sessMu.Lock()
		defer s.sessMu.Unlock()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.readCategoriesUnlocked()
	if err != nil {
		return model.Item{}, err
	}
	if _, _, ok := lookupInDoc(doc, folderKey); !ok {
		return model.Item{}, os.ErrNotExist
	}
	thumbSize := fileBytes(thumb)
	if err := s.checkProjectedStorageUnlocked(size+rawSize+thumbSize, stage.sessionDir); err != nil {
		return model.Item{}, err
	}
	items, err := s.readItemsUnlocked(folderKey)
	if err != nil {
		return model.Item{}, err
	}

	usedIDs, usedLinkNames := make(map[string]struct{}, len(items)), make(map[string]struct{}, len(items))
	for _, it := range items {
		usedIDs[it.ID] = struct{}{}
		usedLinkNames[strings.ToLower(it.LinkName)] = struct{}{}
	}
	now := time.Now().UTC()
	id := newAssetID(now, usedIDs)
	stamp := now.Format(time.RFC3339Nano)
	item := model.Item{ID: id, Sort: nextUploadSort(items), UploadedAt: stamp, UpdatedAt: stamp,
		Filename: "original/" + id + ext, FileSize: size, LinkName: makeUniqueLinkName(id, ext, usedLinkNames),
		Tags: []string{strings.TrimPrefix(ext, ".")}}
	resourceDir := filepath.Join(s.dataDir, "resource", folderKey)
	committed := false
	defer func() {
		if !committed {
			stage.rollback()
		}
	}()
	if err := stage.install(source, resourceDir, item.Filename, false); err != nil {
		return model.Item{}, err
	}
	if companion != "" {
		item.GroupID = "grp_" + id
		item.RawFilename = "original/" + id + "_raw" + filepath.Ext(companion)
		if IsLiveVideoCompanionExt(filepath.Ext(item.RawFilename)) {
			item.Tags = append(item.Tags, "live")
		}
		if err := stage.install(companion, resourceDir, item.RawFilename, false); err != nil {
			return model.Item{}, err
		}
	}
	if thumb != "" {
		item.Thumbnail = ThumbRelForOriginal(item.Filename)
		if err := stage.install(thumb, resourceDir, item.Thumbnail, false); err != nil {
			return model.Item{}, err
		}
	}
	if err := s.publishStagedItemsUnlocked(folderKey, append(items, item), stage, item); err != nil {
		return model.Item{}, err
	}
	committed = true
	s.recordResourceDeltaUnlocked(size + rawSize + thumbSize)
	return item, nil
}

// SaveUploadedFileFromLocalPath shares the exact same streaming upload pipeline
// as multipart. Only remove the assembled file after it has been committed.
func (s *Store) SaveUploadedFileFromLocalPath(folderKey, originalFilename, localPath string) (model.Item, error) {
	src, err := os.Open(localPath)
	if err != nil {
		return model.Item{}, err
	}
	item, err := s.SaveUploadedFile(folderKey, originalFilename, src)
	_ = src.Close()
	if err == nil {
		_ = os.Remove(localPath)
	}
	return item, err
}

func IsLiveVideoCompanionExt(ext string) bool {
	ext = strings.ToLower(strings.TrimSpace(ext))
	return ext == ".mov" || ext == ".m4v"
}
