package store

import (
	"bytes"
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lumehub/internal/model"
)

// Missing legacy thumbnails are rendered on demand, never written into the gallery.
const PreviewPrefix = "thumb/preview/"

func (s *Store) ItemThumbnailRel(folder string, item model.Item) string {
	source := itemDisplayResourceRel(item)
	rel := strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(item.Thumbnail)), "/")
	if rel == "" && !item.UseEdited {
		rel = ThumbRelForOriginal(source)
	}
	if strings.HasPrefix(rel, "thumb/") && filepath.IsLocal(rel) {
		if existing := s.EffectiveThumbnailRel(folder, rel); existing != "" {
			return existing
		}
	}
	if item.ID == "" || strings.ContainsAny(item.ID, "/\\") {
		return ""
	}
	switch originalBaseExtLower(source) {
	case ".jpg", ".jpeg", ".png", ".webp", ".heic", ".gif", ".bmp":
		return PreviewPrefix + url.PathEscape(item.ID) + ".jpg"
	}
	return ""
}

type previewKey struct {
	path     string
	updated  string
	modified time.Time
	size     int64
}

// Only compressed images are retained. Serializing misses also bounds decoder
// memory when a whole page of older images is requested at once.
type previewCache struct {
	renderMu sync.Mutex
	mu       sync.RWMutex
	entries  map[previewKey][]byte
	order    []previewKey
}

func (s *Store) ItemPreview(ctx context.Context, folder, id string) ([]byte, error) {
	items, err := s.ReadItems(folder)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.ID != id {
			continue
		}
		if s.ItemThumbnailRel(folder, item) != PreviewPrefix+url.PathEscape(id)+".jpg" {
			return nil, os.ErrNotExist
		}
		dir := filepath.Join(s.dataDir, "resource", folder)
		rel := filepath.FromSlash(itemDisplayResourceRel(item))
		file, err := os.OpenInRoot(dir, rel)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxInMemoryImageForThumb {
			return nil, os.ErrInvalid
		}
		key := previewKey{filepath.Join(dir, rel), item.UpdatedAt, info.ModTime(), info.Size()}
		return s.previews.render(ctx, key, file)
	}
	return nil, os.ErrNotExist
}

func (c *previewCache) lookup(key previewKey) []byte {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.entries[key]
}

func (c *previewCache) render(ctx context.Context, key previewKey, src io.Reader) ([]byte, error) {
	if data := c.lookup(key); data != nil {
		return data, nil
	}
	c.renderMu.Lock()
	defer c.renderMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if data := c.lookup(key); data != nil {
		return data, nil
	}
	raw, err := io.ReadAll(io.LimitReader(src, maxInMemoryImageForThumb+1))
	if err != nil || int64(len(raw)) != key.size {
		return nil, os.ErrInvalid
	}
	img, ok := decodeGalleryRasterForThumbnail(raw, key.path)
	if !ok {
		return nil, os.ErrInvalid
	}
	var buf bytes.Buffer
	if err := encodeRasterThumbnail(&buf, img, 720, 84, false); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[previewKey][]byte)
	}
	if len(c.order) >= 128 {
		delete(c.entries, c.order[0])
		c.order = c.order[1:]
	}
	c.entries[key] = buf.Bytes()
	c.order = append(c.order, key)
	return buf.Bytes(), nil
}
