package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"lumehub/internal/model"
)

// Keep incomplete uploads and edits outside the served resource tree. Preparing
// a file (including thumbnail generation) must not hold the gallery lock.
type stagedFiles struct {
	dir        string
	moves      []stagedMove
	receiptID  string
	receipt    uploadReceipt
	sessionDir string // completed chunks superseded by the staged file
}

type stagedMove struct{ destination, backup, sessionSource string }

func (s *Store) stage() (*stagedFiles, error) {
	dir, err := os.MkdirTemp(s.dataDir, ".lumehub-stage-")
	if err != nil {
		return nil, err
	}
	return &stagedFiles{dir: dir}, nil
}

func (f *stagedFiles) close() { _ = os.RemoveAll(f.dir) }

func assetExtension(name string) string {
	ext := strings.ToLower(filepath.Ext(filepath.Base(strings.TrimSpace(name))))
	if ext == "" || ext == "." || strings.ContainsAny(ext, "/\\:") {
		return ".bin"
	}
	return ext
}

func (f *stagedFiles) write(name string, src io.Reader) (string, int64, error) {
	if src == nil || !filepath.IsLocal(name) {
		return "", 0, os.ErrInvalid
	}
	file, err := os.OpenFile(filepath.Join(f.dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return "", 0, err
	}
	size, err := io.Copy(file, src)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return file.Name(), size, err
}

func (f *stagedFiles) thumbnail(source string, size int64) string {
	rel := GenerateGalleryThumbnail(f.dir, filepath.Base(source), source, nil, size)
	if rel == "" {
		return ""
	}
	return filepath.Join(f.dir, filepath.FromSlash(rel))
}

// Install a complete file. On edit, retain the previous contents until the
// metadata write has succeeded, so a failed save can restore them.
func (f *stagedFiles) install(src, root, rel string, replace bool) error {
	if !filepath.IsLocal(rel) || strings.Contains(rel, "\\") {
		return os.ErrInvalid
	}
	dst := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	m := stagedMove{destination: dst}
	if f.sessionDir != "" && filepath.Dir(src) == f.sessionDir {
		m.sessionSource = src
	}
	if info, err := os.Lstat(dst); err == nil {
		if !replace || !info.Mode().IsRegular() {
			return os.ErrExist
		}
		m.backup = filepath.Join(f.dir, "backup-"+randomHex(10))
		if err := os.Rename(dst, m.backup); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		if m.backup != "" {
			_ = os.Rename(m.backup, dst)
		}
		return err
	}
	f.moves = append(f.moves, m)
	return nil
}

func (f *stagedFiles) rollback() {
	for i := len(f.moves) - 1; i >= 0; i-- {
		m := f.moves[i]
		if m.sessionSource != "" {
			// Keep verified ranges available if publication fails after the move.
			_ = os.Rename(m.destination, m.sessionSource)
		} else {
			_ = os.Remove(m.destination)
		}
		if m.backup != "" {
			_ = os.Rename(m.backup, m.destination)
		}
	}
}

// Both new uploads and replacements publish the file and its completion
// receipt under the same locks. An unsuccessful edit can reuse its parts.
func (s *Store) publishStagedItemsUnlocked(folderKey string, items []model.Item, stage *stagedFiles, item model.Item) error {
	if stage == nil {
		return s.writeItemsUnlocked(folderKey, items)
	}
	if stage.receiptID != "" {
		stage.receipt.ItemID = item.ID
		if stage.receipt.Target.ItemID != "" {
			stage.receipt.Version = item.UpdatedAt
		}
		if err := s.writeReceipt(stage.receiptID, stage.receipt); err != nil {
			return err
		}
	}
	if err := s.writeItemsUnlocked(folderKey, items); err != nil {
		if stage.receiptID != "" {
			_ = os.Remove(s.receiptPath(stage.receiptID))
		}
		return err
	}
	if stage.sessionDir != "" {
		// Detach in one operation. Removing thousands of parts happens in
		// stage.close after releasing the gallery and session locks.
		if err := os.Rename(stage.sessionDir, filepath.Join(stage.dir, "parts")); err != nil {
			_ = os.RemoveAll(stage.sessionDir)
		}
	}
	return nil
}
