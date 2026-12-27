package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"lumehub/internal/model"
)

const DefaultStorageQuotaBytes = 30 << 30 // 30 GiB

var ErrStorageQuotaExceeded = errors.New("storage quota exceeded")

func (s *Store) storagePath() string {
	return filepath.Join(s.dataDir, "storage.json")
}

func (s *Store) readStorageDocUnlocked() (*model.StorageDoc, error) {
	raw, err := os.ReadFile(s.storagePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			doc := &model.StorageDoc{
				Version:    1,
				QuotaBytes: DefaultStorageQuotaBytes,
				UsedBytes:  0,
			}
			if err := s.writeStorageDocUnlocked(doc); err != nil {
				return nil, err
			}
			return doc, nil
		}
		return nil, err
	}
	var doc model.StorageDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if doc.Version <= 0 {
		doc.Version = 1
	}
	if doc.QuotaBytes <= 0 {
		doc.QuotaBytes = DefaultStorageQuotaBytes
	}
	if doc.UsedBytes < 0 {
		doc.UsedBytes = 0
	}
	return &doc, nil
}

func (s *Store) writeStorageDocUnlocked(doc *model.StorageDoc) error {
	if doc.Version <= 0 {
		doc.Version = 1
	}
	if doc.QuotaBytes <= 0 {
		doc.QuotaBytes = DefaultStorageQuotaBytes
	}
	if doc.UsedBytes < 0 {
		doc.UsedBytes = 0
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomicFile(s.storagePath(), raw)
}

func fileBytes(path string) int64 {
	if path != "" {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return info.Size()
		}
	}
	return 0
}

func treeBytes(root, exclude string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == exclude {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// Album files are mutated under Store.mu. Reuse the measured baseline in a
// burst of uploads, adding exact committed bytes (including items.json). Other
// operations and manual recalculation force a fresh measurement. Temporary
// parts can change concurrently, so measure those separately on each check.
func (s *Store) measureStorageBytesUnlocked(excludeSession string) (int64, error) {
	if s.libraryMeasured.IsZero() || time.Since(s.libraryMeasured) > time.Minute {
		n, err := treeBytes(filepath.Join(s.dataDir, "resource"), "")
		if err != nil {
			return 0, err
		}
		s.libraryBytes = n
		s.libraryMeasured = time.Now()
	}
	parts, err := treeBytes(uploadSessionsRoot(s.dataDir), excludeSession)
	return s.libraryBytes + parts, err
}

// items.json is accounted for by writeItemsUnlocked. Only media deltas go here.
func (s *Store) recordResourceDeltaUnlocked(delta int64) {
	if !s.libraryMeasured.IsZero() {
		s.libraryBytes += delta
	}
	_, _ = s.persistMeasuredStorageUnlocked()
}

func (s *Store) persistMeasuredStorageUnlocked() (int64, error) {
	used, err := s.measureStorageBytesUnlocked("")
	if err != nil {
		return 0, err
	}
	doc, err := s.readStorageDocUnlocked()
	if err != nil {
		return 0, err
	}
	doc.UsedBytes = used
	doc.CalculatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.writeStorageDocUnlocked(doc); err != nil {
		return 0, err
	}
	return used, nil
}

// RecalculateStorageUsed 扫描磁盘并更新 storage.json 中的 usedBytes。
func (s *Store) RecalculateStorageUsed() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.libraryMeasured = time.Time{}
	return s.persistMeasuredStorageUnlocked()
}

// StorageStatus 返回当前配额与用量（不触发全盘扫描）。
func (s *Store) StorageStatus() (model.StorageStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.readStorageDocUnlocked()
	if err != nil {
		return model.StorageStatus{}, err
	}
	return storageStatusFromDoc(doc), nil
}

func storageStatusFromDoc(doc *model.StorageDoc) model.StorageStatus {
	avail := doc.QuotaBytes - doc.UsedBytes
	if avail < 0 {
		avail = 0
	}
	pct := 0.0
	if doc.QuotaBytes > 0 {
		pct = float64(doc.UsedBytes) / float64(doc.QuotaBytes) * 100
		if pct > 100 {
			pct = 100
		}
	}
	return model.StorageStatus{
		QuotaBytes:     doc.QuotaBytes,
		UsedBytes:      doc.UsedBytes,
		AvailableBytes: avail,
		UsedPercent:    pct,
		CalculatedAt:   doc.CalculatedAt,
	}
}

// PatchStorageQuota 更新配额上限（字节）。
func (s *Store) PatchStorageQuota(quotaBytes int64) (model.StorageStatus, error) {
	if quotaBytes <= 0 {
		return model.StorageStatus{}, os.ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.readStorageDocUnlocked()
	if err != nil {
		return model.StorageStatus{}, err
	}
	doc.QuotaBytes = quotaBytes
	if err := s.writeStorageDocUnlocked(doc); err != nil {
		return model.StorageStatus{}, err
	}
	return storageStatusFromDoc(doc), nil
}

// checkStorageQuotaUnlocked 校验新增字节后是否仍在配额内；additionalBytes<=0 时仅检查当前是否已满。
func (s *Store) checkStorageQuotaUnlocked(additionalBytes int64) error {
	return s.checkProjectedStorageUnlocked(additionalBytes, "")
}

// The session being committed will be removed on success. Count its assembled
// original once, without charging the same bytes again as temporary chunks.
func (s *Store) checkProjectedStorageUnlocked(additionalBytes int64, excludeSession string) error {
	used, err := s.measureStorageBytesUnlocked(excludeSession)
	if err != nil {
		return err
	}
	doc, err := s.readStorageDocUnlocked()
	if err != nil {
		return err
	}
	if additionalBytes > 0 && additionalBytes > doc.QuotaBytes-used {
		return ErrStorageQuotaExceeded
	}
	if additionalBytes <= 0 && used >= doc.QuotaBytes {
		return ErrStorageQuotaExceeded
	}
	return nil
}

// touchStorageUsedAfterMutationUnlocked 在资源增删后刷新用量缓存。
func (s *Store) touchStorageUsedAfterMutationUnlocked() {
	s.libraryMeasured = time.Time{}
	_, _ = s.persistMeasuredStorageUnlocked()
}
