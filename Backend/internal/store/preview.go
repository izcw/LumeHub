package store

import (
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
	return itemPreviewRel(item)
}

func itemPreviewRel(item model.Item) string {
	if item.ID != "" && !strings.ContainsAny(item.ID, "/\\") && isRasterSource(itemDisplayResourceRel(item)) {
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

// Only compressed images are retained. Uploads and misses share the cancellable
// decoder queue, while cache hits can return immediately.
type previewCache struct {
	mu      sync.RWMutex
	entries map[previewKey][]byte
	order   []previewKey
}

func (s *Store) ItemPreview(ctx context.Context, folder, id string) ([]byte, error) {
	item, ok := s.ActiveItem(folder, id)
	if !ok {
		return nil, os.ErrNotExist
	}
	return s.PreviewForItem(ctx, folder, item)
}

// PreviewForItem is also used after authorizing a recovery preview separately.
func (s *Store) PreviewForItem(ctx context.Context, folder string, item model.Item) ([]byte, error) {
	if itemPreviewRel(item) != "" {
		dir := filepath.Join(s.dataDir, "resource", folder)
		// For a transient network failure prefer the small, already generated
		// thumbnail. Only a missing or undecodable file needs the source image.
		if thumb := s.ItemThumbnailRel(folder, item); thumb != "" && !strings.HasPrefix(thumb, PreviewPrefix) {
			if data, err := s.previews.fromFile(ctx, dir, thumb, item.UpdatedAt); err == nil || ctx.Err() != nil {
				return data, err
			}
		}
		return s.previews.fromFile(ctx, dir, itemDisplayResourceRel(item), item.UpdatedAt)
	}
	return nil, os.ErrNotExist
}

func (c *previewCache) fromFile(ctx context.Context, dir, rel, updated string) ([]byte, error) {
	path := filepath.FromSlash(rel)
	file, err := os.OpenInRoot(dir, path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return nil, os.ErrInvalid
	}
	key := previewKey{filepath.Join(dir, path), updated, info.ModTime(), info.Size()}
	return c.render(ctx, key, file)
}

func (c *previewCache) lookup(key previewKey) []byte {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.entries[key]
}

func (c *previewCache) render(ctx context.Context, key previewKey, src io.ReaderAt) ([]byte, error) {
	if data := c.lookup(key); data != nil {
		return data, nil
	}
	if err := acquireRasterSlot(ctx); err != nil {
		return nil, err
	}
	defer releaseRasterSlot()
	// Another request for this exact version may have completed while waiting.
	if data := c.lookup(key); data != nil {
		return data, nil
	}
	data, err := decodeThumbnail(ctx, src, key.size, true, false)
	if err != nil {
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
	c.entries[key] = data
	c.order = append(c.order, key)
	return data, nil
}
