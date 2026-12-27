package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lumehub/internal/model"
)

func lookupInDoc(doc *model.CategoriesDoc, folderKey string) (majorIdx, subIdx int, ok bool) {
	for mi := range doc.Categories {
		for sj := range doc.Categories[mi].Subcategories {
			if doc.Categories[mi].Subcategories[sj].FolderKey == folderKey {
				return mi, sj, true
			}
		}
	}
	return -1, -1, false
}

type Store struct {
	dataDir          string
	mu               sync.Mutex
	sessMu           sync.Mutex
	finalizing       map[string]*atomic.Int64 // guarded by sessMu, value is verified bytes
	writers          map[string]map[int]bool
	lastSessionSweep time.Time
	libraryBytes     int64
	libraryMeasured  time.Time
	itemSnapshots    map[string]*itemSnapshot
	categorySnapshot *categorySnapshot
	trashSnapshot    *trashSnapshot
	previews         previewCache
}

func New(dataDir string) *Store {
	return &Store{dataDir: dataDir}
}

// DataDir 返回数据根目录（含 resource 等子目录）。
func (s *Store) DataDir() string {
	return s.dataDir
}

// ThumbRelForOriginal 根据 original/ 下相对路径生成规范缩略图相对路径：同主干名；PNG 为 .png，其余栅格图为 .jpg。
func ThumbRelForOriginal(originalRel string) string {
	originalRel = strings.TrimSpace(originalRel)
	if originalRel == "" {
		return ""
	}
	base := filepath.Base(filepath.ToSlash(originalRel))
	if base == "" || base == "." {
		return ""
	}
	ext := strings.ToLower(filepath.Ext(base))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		return ""
	}
	thumbExt := ".jpg"
	if ext == ".png" {
		thumbExt = ".png"
	}
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp", ".avif", ".heic", ".heif", ".tif", ".tiff", ".jfif", ".ico", ".svg",
		".mp4", ".m4v", ".mov":
		return filepath.ToSlash(filepath.Join("thumb", stem+thumbExt))
	case ".webm", ".mkv", ".avi", ".wmv", ".flv":
		// 非 H.264 MP4 容器：暂不自动生成缩略图
		return ""
	default:
		return ""
	}
}

// EffectiveThumbnailRel 返回 resource/{folderKey} 下实际存在的缩略图相对路径（兼容 .jpeg 配置、canonical .jpg/.png、旧版 *-thumbnail.jpg）。
func (s *Store) EffectiveThumbnailRel(folderKey, thumbRel string) string {
	thumbRel = strings.TrimSpace(thumbRel)
	if thumbRel == "" {
		return ""
	}
	slash := filepath.ToSlash(thumbRel)
	try := func(rel string) bool {
		p := filepath.Join(s.dataDir, "resource", folderKey, filepath.FromSlash(rel))
		info, err := os.Stat(p)
		return err == nil && info.Mode().IsRegular() && info.Size() > 0
	}
	if try(slash) {
		return slash
	}
	if !strings.HasPrefix(strings.ToLower(slash), "thumb/") {
		return ""
	}
	base := filepath.Base(slash)
	stem := strings.TrimSuffix(strings.TrimSuffix(base, filepath.Ext(base)), "-thumbnail")
	if stem == "" {
		return ""
	}
	// Only search the active version's directory. A missing edit preview must
	// never silently display the original (which may be uncropped).
	dir := filepath.Dir(slash)
	candidates := []string{
		filepath.ToSlash(filepath.Join(dir, stem+".jpg")),
		filepath.ToSlash(filepath.Join(dir, stem+".png")),
		filepath.ToSlash(filepath.Join(dir, stem+".jpeg")),
		filepath.ToSlash(filepath.Join(dir, stem+"-thumbnail.jpg")),
	}
	seen := map[string]struct{}{slash: {}}
	for _, c := range candidates {
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		if try(c) {
			return c
		}
	}
	return ""
}

func (s *Store) categoriesPath() string {
	return filepath.Join(s.dataDir, "categories.json")
}

func (s *Store) itemsPath(folderKey string) string {
	return filepath.Join(s.dataDir, "resource", folderKey, "items.json")
}

func (s *Store) ReadCategories() (*model.CategoriesDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readCategoriesUnlocked()
}

// Keep readers on the last complete document if writing the new one fails.
func writeAtomicFile(path string, raw []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".metadata-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(raw); err == nil {
		err = f.Chmod(0644)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return nil
}

func (s *Store) writeCategoriesUnlocked(doc *model.CategoriesDoc) error {
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	s.categorySnapshot = nil
	return writeAtomicFile(s.categoriesPath(), raw)
}

func (s *Store) ReadItems(folderKey string) ([]model.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.readItemsUnlocked(folderKey)
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) readItemsUnlocked(folderKey string) ([]model.Item, error) {
	snap, err := s.itemsSnapshotUnlocked(folderKey)
	if err != nil || snap == nil {
		return nil, err
	}
	return cloneItems(snap.items), nil
}

func (s *Store) writeItemsUnlocked(folderKey string, items []model.Item) error {
	doc := model.ItemsDoc{Items: items}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	path := s.itemsPath(folderKey)
	before := fileBytes(path)
	if err := writeAtomicFile(path, raw); err != nil {
		return err
	}
	if !s.libraryMeasured.IsZero() {
		s.libraryBytes += int64(len(raw)) - before
	}
	// Publish the new metadata immediately. The next upload in a batch should
	// not have to re-read and decode the entire gallery from disk.
	if fi, err := os.Stat(path); err == nil {
		s.cacheItemsUnlocked(folderKey, fi, cloneItems(items))
	} else {
		delete(s.itemSnapshots, folderKey)
	}
	return nil
}

func (s *Store) UpdateCategoryLayout(folderKey string, layout model.Layout) (*model.Subcategory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.readCategoriesUnlocked()
	if err != nil {
		return nil, err
	}
	foundMajor, foundSub, ok := lookupInDoc(doc, folderKey)
	if !ok {
		return nil, os.ErrNotExist
	}
	doc.Categories[foundMajor].Subcategories[foundSub].Layout = layout
	if err := s.writeCategoriesUnlocked(doc); err != nil {
		return nil, err
	}
	c := doc.Categories[foundMajor].Subcategories[foundSub]
	return &c, nil
}

func (s *Store) UpdateCategoryItemOrder(
	folderKey string,
	orderedItemIDs []string,
	masonryPlacement map[string]model.MasonryPosition,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.readCategoriesUnlocked()
	if err != nil {
		return err
	}
	mi, sj, ok := lookupInDoc(doc, folderKey)
	if !ok {
		return os.ErrNotExist
	}

	items, err := s.readItemsUnlocked(folderKey)
	if err != nil {
		return err
	}

	byID := make(map[string]model.Item, len(items))
	for _, it := range items {
		if it.ID == "" {
			continue
		}
		byID[it.ID] = it
	}

	used := make(map[string]struct{}, len(orderedItemIDs))
	ordered := make([]model.Item, 0, len(items))
	for _, id := range orderedItemIDs {
		if id == "" {
			continue
		}
		if _, exists := used[id]; exists {
			continue
		}
		it, ok := byID[id]
		if !ok {
			continue
		}
		used[id] = struct{}{}
		ordered = append(ordered, it)
	}
	for _, it := range items {
		if it.ID == "" {
			continue
		}
		if _, ok := used[it.ID]; ok {
			continue
		}
		ordered = append(ordered, it)
	}

	for i := range ordered {
		ordered[i].Sort = (i + 1) * 10
		if masonryPlacement != nil {
			if pos, ok := masonryPlacement[ordered[i].ID]; ok && pos.Col >= 0 && pos.Row >= 0 {
				ordered[i].MasonryCol = pos.Col + 1
				ordered[i].MasonryRow = pos.Row + 1
			}
		}
	}

	if err := s.writeItemsUnlocked(folderKey, ordered); err != nil {
		return err
	}

	doc.Categories[mi].Subcategories[sj].ItemSortBy = "sort"
	return s.writeCategoriesUnlocked(doc)
}

func (s *Store) readCategoriesUnlocked() (*model.CategoriesDoc, error) {
	snap, err := s.categoriesSnapshotUnlocked()
	if err != nil {
		return nil, err
	}
	doc := snap.doc
	doc.Categories = make([]model.Category, len(snap.doc.Categories))
	for i, c := range snap.doc.Categories {
		doc.Categories[i] = cloneCategory(c)
	}
	return &doc, nil
}

func (s *Store) GetCategoryByFolderKey(folderKey string) (*model.Subcategory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.readCategoriesUnlocked()
	if err != nil {
		return nil, err
	}
	mi, sj, ok := lookupInDoc(doc, folderKey)
	if !ok {
		return nil, os.ErrNotExist
	}
	c := doc.Categories[mi].Subcategories[sj]
	return &c, nil
}

// LookupFolderInCategories 在 categories.json 中查找 folderKey 所属大分类与二级。
func (s *Store) LookupFolderInCategories(folderKey string) (model.Category, model.Subcategory, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.categoriesSnapshotUnlocked()
	if err != nil {
		return model.Category{}, model.Subcategory{}, false
	}
	mi, sj, ok := lookupInDoc(&snap.doc, folderKey)
	if !ok {
		return model.Category{}, model.Subcategory{}, false
	}
	major := cloneCategory(snap.doc.Categories[mi])
	return major, major.Subcategories[sj], true
}
