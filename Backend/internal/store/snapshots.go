package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"lumehub/internal/model"
)

// Under Store.mu. Published snapshots are immutable. Callers that sort, filter
// or edit items receive independent copies, including slice and pointer fields.
type categorySnapshot struct {
	info os.FileInfo
	doc  model.CategoriesDoc
}
type itemSnapshot struct {
	info    os.FileInfo
	items   []model.Item
	ids     map[string]int
	files   map[string]resourceEntry
	aliases map[string]int
}
type resourceEntry struct {
	index int
	path  string
}

func clonePublic(v *bool) *bool {
	if v == nil {
		return nil
	}
	b := *v
	return &b
}
func cloneCategory(c model.Category) model.Category {
	c.Public = clonePublic(c.Public)
	c.Subcategories = slices.Clone(c.Subcategories)
	for i := range c.Subcategories {
		c.Subcategories[i].Public = clonePublic(c.Subcategories[i].Public)
	}
	return c
}
func cloneItem(it model.Item) model.Item {
	it.Tags = slices.Clone(it.Tags)
	return it
}
func cloneItems(items []model.Item) []model.Item {
	cloned := slices.Clone(items)
	for i := range cloned {
		cloned[i].Tags = slices.Clone(cloned[i].Tags)
	}
	return cloned
}

func (s *Store) cacheItemsUnlocked(folder string, info os.FileInfo, items []model.Item) *itemSnapshot {
	if s.itemSnapshots == nil {
		s.itemSnapshots = make(map[string]*itemSnapshot)
	}
	snap := &itemSnapshot{info: info, items: items}
	s.itemSnapshots[folder] = snap
	return snap
}

func sameSnapshot(a, b os.FileInfo) bool {
	return a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && os.SameFile(a, b)
}
func (s *Store) categoriesSnapshotUnlocked() (*categorySnapshot, error) {
	path := s.categoriesPath()
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if c := s.categorySnapshot; c != nil && sameSnapshot(c.info, fi) {
		return c, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &categorySnapshot{info: fi}
	if err := json.Unmarshal(raw, &c.doc); err != nil {
		return nil, err
	}
	s.categorySnapshot = c
	return c, nil
}

func (s *Store) itemsSnapshotUnlocked(folder string) (*itemSnapshot, error) {
	path := s.itemsPath(folder)
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		delete(s.itemSnapshots, folder)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if c := s.itemSnapshots[folder]; c != nil && sameSnapshot(c.info, fi) {
		return c, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc model.ItemsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	return s.cacheItemsUnlocked(folder, fi, doc.Items), nil
}

// Build the path index lazily. Batch uploads which only append metadata don't
// need to rebuild an alias index until an asset is actually requested.
func (c *itemSnapshot) index() {
	if c.ids != nil {
		return
	}
	c.ids = make(map[string]int, len(c.items))
	c.files = make(map[string]resourceEntry, len(c.items)*2)
	c.aliases = make(map[string]int, len(c.items)*2)
	for i, it := range c.items {
		c.ids[it.ID] = i
		for _, rel := range []string{it.Filename, it.RawFilename, it.EditedFilename, it.Thumbnail, it.OriginalThumbnail, ThumbRelForOriginal(it.Filename)} {
			rel = strings.Trim(filepath.ToSlash(strings.TrimSpace(rel)), "/")
			if rel == "" || !filepath.IsLocal(rel) || strings.Contains(rel, "\\") {
				continue
			}
			c.files[strings.ToLower(rel)] = resourceEntry{i, rel}
			if strings.HasPrefix(rel, "thumb/") {
				stem := strings.TrimSuffix(strings.TrimSuffix(rel, filepath.Ext(rel)), "-thumbnail")
				for _, suffix := range []string{".jpg", ".jpeg", ".png", "-thumbnail.jpg"} {
					key := strings.ToLower(stem + suffix)
					if _, ok := c.files[key]; !ok {
						c.files[key] = resourceEntry{i, rel}
					}
				}
			}
		}
		alias := strings.ToLower(strings.TrimSpace(it.LinkName))
		if alias == "" {
			continue
		}
		for _, key := range []string{strings.TrimSuffix(alias, filepath.Ext(alias)), alias} {
			if _, found := c.aliases[key]; !found && key != "" {
				c.aliases[key] = i
			}
		}
	}
}

func (s *Store) ActiveItem(folder, id string) (model.Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.itemsSnapshotUnlocked(folder)
	if err != nil || c == nil {
		return model.Item{}, false
	}
	c.index()
	index, ok := c.ids[id]
	if !ok {
		return model.Item{}, false
	}
	return cloneItem(c.items[index]), true
}

type ResourceLookup int

const (
	ResourcePath ResourceLookup = iota
	PublishedAlias
	OriginalAlias
)

// Only indexed files can be served. Files kept on disk for recovery are not
// public resources and must never fall through to a static file server.
func (s *Store) ActiveResource(folder, raw string, lookup ResourceLookup) (string, string, bool) {
	key := strings.ToLower(strings.Trim(filepath.ToSlash(strings.TrimSpace(raw)), "/"))
	if key == "" || strings.Contains(key, "\\") || !filepath.IsLocal(key) {
		return "", "", false
	}
	s.mu.Lock()
	c, err := s.itemsSnapshotUnlocked(folder)
	if err != nil || c == nil {
		s.mu.Unlock()
		return "", "", false
	}
	c.index()
	entry, found := c.files[key]
	if lookup != ResourcePath || !found {
		i, ok := c.aliases[key]
		if !ok {
			s.mu.Unlock()
			return "", "", false
		}
		entry = resourceEntry{i, itemDisplayResourceRel(c.items[i])}
		if lookup == OriginalAlias {
			entry.path = itemCanonicalResourceRel(c.items[i])
		}
	}
	revision := c.items[entry.index].UpdatedAt
	s.mu.Unlock()
	rel := entry.path
	if strings.HasPrefix(rel, "thumb/") {
		if actual := s.EffectiveThumbnailRel(folder, rel); actual != "" {
			rel = actual
		}
	}
	return rel, revision, rel != "" && filepath.IsLocal(rel) && !strings.Contains(rel, "\\")
}

type trashSnapshot struct {
	info    os.FileInfo
	entries map[[2]string]model.TrashEntry
}

// Recycle-bin thumbnails arrive in parallel. Index trash.json once per
// revision while checking the retention deadline on every request.
func (s *Store) TrashedItem(folder, id string) (model.Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, err := os.Stat(s.trashPath())
	if err != nil {
		return model.Item{}, false
	}
	if s.trashSnapshot == nil || !sameSnapshot(s.trashSnapshot.info, info) {
		items, err := s.readTrashUnlocked()
		if err != nil {
			return model.Item{}, false
		}
		entries := make(map[[2]string]model.TrashEntry, len(items))
		for _, entry := range items {
			entries[[2]string{entry.FolderKey, entry.Item.ID}] = entry
		}
		s.trashSnapshot = &trashSnapshot{info: info, entries: entries}
	}
	entry, ok := s.trashSnapshot.entries[[2]string{folder, id}]
	if !ok || isTrashExpired(entry.DeletedAt, time.Now()) {
		return model.Item{}, false
	}
	return cloneItem(entry.Item), true
}
