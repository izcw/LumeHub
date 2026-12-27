package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"lumehub/internal/model"
)

func sanitizeLinkStem(raw, fileExt string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.ContainsAny(raw, "/\\") || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return "", os.ErrInvalid
	}
	// linkName may include the underlying file's extension. Only remove that
	// one transport suffix, preserving every dot in the public alias.
	stem := raw
	if ext := filepath.Ext(raw); strings.EqualFold(ext, fileExt) {
		stem = strings.TrimSuffix(raw, ext)
	}
	if stem == "" || stem == "." || stem == ".." {
		return "", os.ErrInvalid
	}
	return stem, nil
}

func linkStemFromName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func composeLinkName(stem, ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return stem + ext
}

func itemResourcePaths(resourceDir string, it model.Item) []string {
	var out []string
	add := func(rel string) {
		rel = strings.TrimSpace(filepath.ToSlash(rel))
		if rel == "" {
			return
		}
		out = append(out, filepath.Join(resourceDir, filepath.FromSlash(rel)))
	}
	add(it.Filename)
	add(it.EditedFilename)
	add(it.Thumbnail)
	if it.OriginalThumbnail != it.Thumbnail {
		add(it.OriginalThumbnail)
	}
	add(it.RawFilename)
	return out
}

func editedRelForItem(itemID, uploadName string) string {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(uploadName)))
	if ext == "" {
		ext = ".jpg"
	}
	return filepath.ToSlash(filepath.Join("edited", itemID+ext))
}

func removeAndCount(path string) int64 {
	n := fileBytes(path)
	if err := os.Remove(path); err != nil {
		return 0
	}
	return n
}

func removeSupersededThumbnail(resourceDir, previous, current string) int64 {
	rel := filepath.Clean(filepath.FromSlash(previous))
	if strings.HasPrefix(filepath.ToSlash(rel), "thumb/") && rel != filepath.Clean(filepath.FromSlash(current)) {
		return removeAndCount(filepath.Join(resourceDir, rel))
	}
	return 0
}

var ErrItemChanged = errors.New("resource changed while editing")

// OpenItemForEdit resolves only a registered item, never a client-supplied path.
// The resulting handle remains readable if another editor publishes a new version.
func (s *Store) OpenItemForEdit(folderKey, itemID string) (model.Item, *os.File, error) {
	return s.openItemSource(folderKey, itemID, false)
}

func (s *Store) openItemSource(folderKey, itemID string, original bool) (model.Item, *os.File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.readCategoriesUnlocked()
	if err != nil {
		return model.Item{}, nil, err
	}
	if _, _, ok := lookupInDoc(doc, folderKey); !ok {
		return model.Item{}, nil, os.ErrNotExist
	}
	items, err := s.readItemsUnlocked(folderKey)
	if err != nil {
		return model.Item{}, nil, err
	}
	for _, it := range items {
		if it.ID != itemID {
			continue
		}
		rel := itemDisplayResourceRel(it)
		if original {
			rel = itemCanonicalResourceRel(it)
		}
		if !filepath.IsLocal(rel) || (!strings.HasPrefix(rel, "original/") && !strings.HasPrefix(rel, "edited/")) {
			return model.Item{}, nil, os.ErrInvalid
		}
		f, err := os.OpenInRoot(filepath.Join(s.dataDir, "resource", folderKey), filepath.FromSlash(rel))
		if err != nil {
			return model.Item{}, nil, err
		}
		if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
			f.Close()
			return model.Item{}, nil, os.ErrInvalid
		}
		return it, f, nil
	}
	return model.Item{}, nil, os.ErrNotExist
}

// Browser-generated previews go through the same transactional path as edits.
func (s *Store) SetItemThumbnailFromReader(folderKey, itemID string, src io.Reader, _ int64) (model.Item, error) {
	if src == nil {
		return model.Item{}, os.ErrInvalid
	}
	return s.PatchCategoryItem(folderKey, itemID, PatchCategoryItemInput{Poster: src})
}

// DeleteCategoryItem 将条目移入回收站（软删除，保留磁盘文件）。
func (s *Store) DeleteCategoryItem(folderKey, itemID string) error {
	return s.MoveCategoryItemToTrash(folderKey, itemID)
}

type PatchCategoryItemInput struct {
	SetLinkName       bool
	LinkName          string
	SetTitle          bool
	Title             string
	HasTags           bool
	Tags              []string
	File              io.Reader
	Filename          string
	SaveAsEdited      bool
	ReplaceOriginal   bool
	RevertEdited      bool
	ExpectedUpdatedAt *string
	// Render writes a new edited version without loading the output into memory.
	Render func(destination string) error
	Poster io.Reader
}

// PatchCategoryItem 更新元数据；File 可写入 edited/（默认）或覆盖 original/。
func (s *Store) PatchCategoryItem(folderKey, itemID string, in PatchCategoryItemInput) (model.Item, error) {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" || strings.ContainsAny(itemID, "/\\") || (in.File != nil && in.Render != nil) {
		return model.Item{}, os.ErrInvalid
	}
	hasFile := in.File != nil || in.Render != nil
	if in.RevertEdited && (hasFile || in.Poster != nil) {
		return model.Item{}, os.ErrInvalid
	}
	var stage *stagedFiles
	var source, thumb string
	var size int64
	var err error
	if hasFile || in.Poster != nil || in.RevertEdited {
		stage, err = s.stage()
		if err != nil {
			return model.Item{}, err
		}
		defer stage.close()
	}
	var originalThumb string
	if in.RevertEdited {
		// Reuse the original preview (including client-generated posters) and
		// only regenerate missing legacy files, outside the metadata lock.
		snapshot, src, err := s.openItemSource(folderKey, itemID, true)
		if err != nil {
			return model.Item{}, err
		}
		if in.ExpectedUpdatedAt != nil && snapshot.UpdatedAt != *in.ExpectedUpdatedAt {
			src.Close()
			return model.Item{}, ErrItemChanged
		}
		in.ExpectedUpdatedAt = &snapshot.UpdatedAt
		if rel := snapshot.OriginalThumbnail; filepath.IsLocal(rel) && strings.HasPrefix(rel, "thumb/") {
			originalThumb = s.EffectiveThumbnailRel(folderKey, rel)
		}
		if originalThumb == "" {
			if info, err := src.Stat(); err == nil {
				thumb = stage.thumbnail(src.Name(), info.Size())
			}
		}
		_ = src.Close()
	}
	if hasFile {
		name := "asset" + assetExtension(in.Filename)
		if in.Render != nil {
			source = filepath.Join(stage.dir, name)
			if err = in.Render(source); err != nil {
				return model.Item{}, err
			}
			fi, err := os.Stat(source)
			if err != nil {
				return model.Item{}, err
			}
			size = fi.Size()
		} else {
			source, size, err = stage.write(name, in.File)
			if err != nil {
				return model.Item{}, err
			}
		}
		if size == 0 {
			return model.Item{}, os.ErrInvalid
		}
		if in.Poster == nil {
			thumb = stage.thumbnail(source, size)
		}
	}
	if in.Poster != nil {
		path, n, err := stage.write("poster", in.Poster)
		if err != nil {
			return model.Item{}, err
		}
		f, err := os.Open(path)
		if err != nil {
			return model.Item{}, err
		}
		thumb = filepath.Join(stage.dir, "cover.jpg")
		err = saveRasterThumbnail(thumb, f, n)
		_ = f.Close()
		if err != nil {
			return model.Item{}, os.ErrInvalid
		}
	}
	return s.applyStagedItemPatch(folderKey, itemID, in, stage, source, size, thumb, originalThumb)
}

// Count only the bytes that remain after publishing this version. The old
// original is retained when the incoming file is saved as an edit.
func (s *Store) replacementDelta(folder string, previous model.Item, size int64, saveAsEdited bool) int64 {
	if !saveAsEdited {
		size -= s.statResourceFileSize(folder, itemCanonicalResourceRel(previous))
		if old := previous.OriginalThumbnail; old != previous.Thumbnail && strings.HasPrefix(old, "thumb/") {
			size -= s.statResourceFileSize(folder, old)
		}
	}
	// The first edit preserves the original thumbnail for later restoration.
	if old := previous.Thumbnail; strings.HasPrefix(old, "thumb/") &&
		(!saveAsEdited || (previous.UseEdited && old != previous.OriginalThumbnail)) {
		size -= s.statResourceFileSize(folder, old)
	}
	if old := previous.EditedFilename; strings.HasPrefix(old, "edited/") {
		size -= s.statResourceFileSize(folder, old)
	}
	return size
}

// Multipart edits and verified uploads use one version check, file swap,
// metadata write and rollback. A chunked file is moved directly from its
// session, never copied into memory or assembled into a second large file.
func (s *Store) applyStagedItemPatch(folderKey, itemID string, in PatchCategoryItemInput, stage *stagedFiles, source string, size int64, thumb, originalThumb string) (model.Item, error) {
	if stage != nil && stage.receiptID != "" {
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

	items, err := s.readItemsUnlocked(folderKey)
	if err != nil {
		return model.Item{}, err
	}

	idx := -1
	for i, it := range items {
		if it.ID == itemID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return model.Item{}, os.ErrNotExist
	}

	item := items[idx]
	resourceDir := filepath.Join(s.dataDir, "resource", folderKey)

	if in.ExpectedUpdatedAt != nil && *in.ExpectedUpdatedAt != item.UpdatedAt {
		return model.Item{}, ErrItemChanged
	}
	if in.Poster != nil {
		ext := originalBaseExtLower(itemDisplayResourceRel(item))
		_, browserVideo := videoExtUnsupported[ext]
		if !isRasterSource(item.Filename) && !isVideoOriginalExt(ext) && !browserVideo {
			return model.Item{}, os.ErrInvalid
		}
	}
	if in.SetLinkName {
		ext := filepath.Ext(filepath.Base(item.Filename))
		if ext == "" {
			ext = ".jpg"
		}
		stem, err := sanitizeLinkStem(in.LinkName, ext)
		if err != nil {
			return model.Item{}, err
		}
		ln := composeLinkName(stem, ext)
		// Both the canonical alias and the legacy filename form are routable.
		conflicts := func(name string) bool {
			return strings.EqualFold(name, stem) || strings.EqualFold(name, ln)
		}
		if conflicts("system") {
			return model.Item{}, os.ErrExist
		}
		for _, maj := range doc.Categories {
			for _, sub := range maj.Subcategories {
				otherFK := strings.TrimSpace(sub.FolderKey)
				if otherFK == "" {
					continue
				}
				if conflicts(otherFK) {
					return model.Item{}, os.ErrExist
				}
				others, err := s.readItemsUnlocked(otherFK)
				if err != nil {
					return model.Item{}, err
				}
				for _, other := range others {
					if other.ID == itemID && otherFK == folderKey {
						continue
					}
					name := strings.TrimSpace(other.LinkName)
					if name == "" {
						name = filepath.Base(other.Filename)
					}
					if conflicts(name) || conflicts(linkStemFromName(name)) {
						return model.Item{}, os.ErrExist
					}
				}
			}
		}
		item.LinkName = ln
	}

	if in.SetTitle {
		item.Title = strings.TrimSpace(in.Title)
	}

	if in.HasTags {
		clean := make([]string, 0, len(in.Tags))
		seen := make(map[string]struct{}, len(in.Tags))
		for _, t := range in.Tags {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			key := strings.ToLower(t)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			clean = append(clean, t)
		}
		item.Tags = clean
	}

	previous := items[idx]
	committed := false
	if stage != nil {
		defer func() {
			if !committed {
				stage.rollback()
			}
		}()
	}
	if source != "" {
		saveAsEdited := in.SaveAsEdited && !in.ReplaceOriginal
		dstRel := itemCanonicalResourceRel(item)
		if saveAsEdited {
			dstRel = editedRelForItem(itemID, in.Filename)
			if !item.UseEdited {
				if rel := s.ItemThumbnailRel(folderKey, item); !strings.HasPrefix(rel, PreviewPrefix) {
					item.OriginalThumbnail = rel
				}
			}
			item.EditedFilename = dstRel
			item.UseEdited = true
			if item.FileSize <= 0 {
				item.FileSize = s.statResourceFileSize(folderKey, itemCanonicalResourceRel(item))
			}
		} else {
			item.EditedFilename = ""
			item.OriginalThumbnail = ""
			item.UseEdited = false
			item.FileSize = size
		}
		if delta := s.replacementDelta(folderKey, previous, size, saveAsEdited) + fileBytes(thumb); delta > 0 {
			if err := s.checkProjectedStorageUnlocked(delta, stage.sessionDir); err != nil {
				return model.Item{}, err
			}
		}
		if err := stage.install(source, resourceDir, dstRel, true); err != nil {
			return model.Item{}, err
		}
	}
	if in.RevertEdited {
		item.UseEdited = false
		item.OriginalThumbnail = ""
	}
	if stage != nil {
		item.Thumbnail = originalThumb
		if thumb != "" {
			rel := "thumb/" + itemID + filepath.Ext(thumb)
			if item.UseEdited {
				rel = "thumb/edited/" + itemID + filepath.Ext(thumb)
			}
			if in.Poster != nil && source == "" {
				info, err := os.Stat(thumb)
				if err != nil {
					return model.Item{}, err
				}
				if delta := info.Size() - s.statResourceFileSize(folderKey, previous.Thumbnail); delta > 0 {
					if err := s.checkStorageQuotaUnlocked(delta); err != nil {
						return model.Item{}, err
					}
				}
			}
			if err := stage.install(thumb, resourceDir, rel, true); err != nil {
				return model.Item{}, err
			}
			item.Thumbnail = rel
		}
	}
	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	items[idx] = item
	if err := s.publishStagedItemsUnlocked(folderKey, items, stage, item); err != nil {
		return model.Item{}, err
	}
	committed = true
	// No need to walk the entire resource tree after every poster or edit.
	// The staging backups still describe the exact bytes replaced on disk.
	var delta int64
	if stage != nil {
		for _, move := range stage.moves {
			delta += fileBytes(move.destination) - fileBytes(move.backup)
		}
		if previous.Thumbnail != item.OriginalThumbnail {
			delta -= removeSupersededThumbnail(resourceDir, previous.Thumbnail, item.Thumbnail)
		}
		if previous.OriginalThumbnail != item.OriginalThumbnail {
			delta -= removeSupersededThumbnail(resourceDir, previous.OriginalThumbnail, item.Thumbnail)
		}
		if old := previous.EditedFilename; old != item.EditedFilename && strings.HasPrefix(filepath.ToSlash(filepath.Clean(old)), "edited/") && !strings.EqualFold(old, item.EditedFilename) {
			delta -= removeAndCount(filepath.Join(resourceDir, filepath.FromSlash(old)))
		}
	}
	s.recordResourceDeltaUnlocked(delta)
	return item, nil
}

func appendUniqueTag(tags []string, tag string) []string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return tags
	}
	for _, t := range tags {
		if strings.EqualFold(t, tag) {
			return tags
		}
	}
	return append(tags, tag)
}

// AttachItemCompanionRaw 为已有条目附加伴生文件（如实况图 MOV）。
func (s *Store) AttachItemCompanionRaw(folderKey, itemID, rawFilename string, raw io.Reader) (model.Item, error) {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" || raw == nil {
		return model.Item{}, os.ErrInvalid
	}
	rawExt := strings.ToLower(filepath.Ext(strings.TrimSpace(rawFilename)))
	if rawExt == "" {
		rawExt = ".mov"
	}
	if !IsLiveVideoCompanionExt(rawExt) {
		return model.Item{}, os.ErrInvalid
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

	items, err := s.readItemsUnlocked(folderKey)
	if err != nil {
		return model.Item{}, err
	}

	idx := -1
	var item model.Item
	for i, it := range items {
		if it.ID == itemID {
			idx = i
			item = it
			break
		}
	}
	if idx < 0 {
		return model.Item{}, os.ErrNotExist
	}

	resourceDir := filepath.Join(s.dataDir, "resource", folderKey)
	if strings.TrimSpace(item.RawFilename) != "" {
		oldPath := filepath.Join(resourceDir, filepath.FromSlash(item.RawFilename))
		_ = os.Remove(oldPath)
	}

	rawStoredPath := filepath.ToSlash(filepath.Join("original", itemID+"_raw"+rawExt))
	rawData, err := io.ReadAll(raw)
	if err != nil {
		return model.Item{}, err
	}
	if err := s.checkStorageQuotaUnlocked(int64(len(rawData))); err != nil {
		return model.Item{}, err
	}
	if err := os.WriteFile(filepath.Join(resourceDir, filepath.FromSlash(rawStoredPath)), rawData, 0o644); err != nil {
		return model.Item{}, err
	}

	item.RawFilename = rawStoredPath
	if strings.TrimSpace(item.GroupID) == "" {
		item.GroupID = "grp_" + itemID
	}
	item.Tags = appendUniqueTag(item.Tags, "live")
	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	items[idx] = item
	if err := s.writeItemsUnlocked(folderKey, items); err != nil {
		return model.Item{}, err
	}
	s.touchStorageUsedAfterMutationUnlocked()
	return item, nil
}

func moveItemResourceFiles(srcDir, dstDir string, it model.Item) error {
	for _, abs := range itemResourcePaths(srcDir, it) {
		info, err := os.Stat(abs)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if info.IsDir() {
			continue
		}
		rel, err := filepath.Rel(srcDir, abs)
		if err != nil {
			return err
		}
		dstPath := filepath.Join(dstDir, rel)
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return err
		}
		if err := os.Rename(abs, dstPath); err != nil {
			return err
		}
	}
	return nil
}

// MoveCategoryItem 将条目从当前二级目录转移到同一大分类下的另一二级目录。
func (s *Store) MoveCategoryItem(fromFolderKey, toFolderKey, itemID string) error {
	fromFolderKey = strings.TrimSpace(fromFolderKey)
	toFolderKey = strings.TrimSpace(toFolderKey)
	itemID = strings.TrimSpace(itemID)
	if fromFolderKey == "" || toFolderKey == "" || itemID == "" {
		return os.ErrInvalid
	}
	if fromFolderKey == toFolderKey {
		return os.ErrInvalid
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.readCategoriesUnlocked()
	if err != nil {
		return err
	}
	srcMajorIdx, _, srcOk := lookupInDoc(doc, fromFolderKey)
	dstMajorIdx, _, dstOk := lookupInDoc(doc, toFolderKey)
	if !srcOk || !dstOk {
		return os.ErrNotExist
	}
	if srcMajorIdx != dstMajorIdx {
		return os.ErrInvalid
	}

	srcItems, err := s.readItemsUnlocked(fromFolderKey)
	if err != nil {
		return err
	}
	idx := -1
	var item model.Item
	for i, it := range srcItems {
		if it.ID == itemID {
			idx = i
			item = it
			break
		}
	}
	if idx < 0 {
		return os.ErrNotExist
	}

	dstItems, err := s.readItemsUnlocked(toFolderKey)
	if err != nil {
		return err
	}
	for _, other := range dstItems {
		if other.ID == itemID {
			return os.ErrExist
		}
		if item.LinkName != "" && other.LinkName != "" &&
			strings.EqualFold(item.LinkName, other.LinkName) {
			return os.ErrExist
		}
	}

	srcDir := filepath.Join(s.dataDir, "resource", fromFolderKey)
	dstDir := filepath.Join(s.dataDir, "resource", toFolderKey)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	if err := moveItemResourceFiles(srcDir, dstDir, item); err != nil {
		return err
	}

	srcItems = append(srcItems[:idx], srcItems[idx+1:]...)
	if err := s.writeItemsUnlocked(fromFolderKey, srcItems); err != nil {
		return err
	}

	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	dstItems = append(dstItems, item)
	if err := s.writeItemsUnlocked(toFolderKey, dstItems); err != nil {
		return err
	}
	return nil
}
