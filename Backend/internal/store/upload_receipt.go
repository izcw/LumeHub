package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"lumehub/internal/model"
)

// The delivery key identifies a single selection, not the file. An intentional
// second upload of the same file gets a new key. No user data goes into URLs.
type UploadIdentity struct {
	Owner string
	Key   string
}

type uploadReceipt struct {
	Target   UploadTarget `json:",omitzero"`
	Version  string       `json:",omitempty"`
	Owner    string
	Folder   string
	ItemID   string
	Sum      string
	PartsSum string `json:",omitempty"`
}

var ErrUploadRetired = errors.New("completed upload is no longer in this gallery")

func validSessionID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (u UploadIdentity) id(folder, mode string) (string, error) {
	if u.Key == "" {
		return randomHex(16), nil
	}
	if !validSessionID(u.Key) || u.Owner == "" {
		return "", os.ErrInvalid
	}
	sum := sha256.Sum256([]byte(mode + "\x00" + u.Owner + "\x00" + folder + "\x00" + u.Key))
	return hex.EncodeToString(sum[:16]), nil
}

func (s *Store) receiptDir() string { return filepath.Join(s.dataDir, "upload_receipts") }

func (s *Store) receiptPath(id string) string { return filepath.Join(s.receiptDir(), id+".json") }

// Called under sessMu before committing items.json. A failed publication
// removes its receipt. A lost HTTP response can then be replayed after restart.
func (s *Store) writeReceipt(id string, receipt uploadReceipt) error {
	if err := os.MkdirAll(s.receiptDir(), 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.receiptDir(), ".receipt-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.receiptPath(id))
}

func (s *Store) completedUnlocked(id, folder, owner, itemID string) (model.Item, string, error) {
	raw, err := os.ReadFile(s.receiptPath(id))
	if err != nil {
		return model.Item{}, "", err
	}
	var receipt uploadReceipt
	if err = json.Unmarshal(raw, &receipt); err != nil {
		return model.Item{}, "", err
	}
	if receipt.Owner != owner || receipt.Folder != folder || receipt.Target.ItemID != itemID {
		return model.Item{}, "", os.ErrNotExist
	}
	item, ok := s.ActiveItem(folder, receipt.ItemID)
	if !ok {
		return model.Item{}, "", ErrUploadRetired
	}
	// Returning a later version to a retry could attach a stale client
	// video poster to the wrong file. Only replay the published revision.
	if itemID != "" && item.UpdatedAt != receipt.Version {
		return model.Item{}, "", ErrItemChanged
	}
	return item, receipt.Sum, nil
}

// Check ownership before status, cancel, chunk and completion requests.
// Old, ownerless sessions remain available to authorized gallery managers.
func (s *Store) UploadState(id, folder, owner string) (model.Item, string, error) {
	return s.UploadStateFor(id, folder, owner, "")
}

func (s *Store) UploadStateFor(id, folder, owner, itemID string) (model.Item, string, error) {
	if !validSessionID(id) {
		return model.Item{}, "", os.ErrNotExist
	}
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	// A crash or a sharing violation can leave a committed session's parts
	// on disk. A published receipt always takes precedence over those parts.
	if item, sum, err := s.completedUnlocked(id, folder, owner, itemID); !errors.Is(err, os.ErrNotExist) {
		return item, sum, err
	}
	meta, err := readUploadSessionMeta(s.uploadSessionDir(id))
	if err != nil {
		return model.Item{}, "", err
	}
	if meta.Target.ItemID != itemID || meta.FolderKey != folder || (meta.Owner != "" && meta.Owner != owner) {
		return model.Item{}, "", os.ErrNotExist
	}
	return model.Item{}, "", nil
}

func (s *Store) reserveDirectUpload(id, folder, owner string) (model.Item, error) {
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	s.cleanupStaleUploadSessionsUnlocked()
	if s.finalizing[id] != nil {
		return model.Item{}, ErrUploadFinalizing
	}
	old, _, err := s.completedUnlocked(id, folder, owner, "")
	if !errors.Is(err, os.ErrNotExist) {
		return old, err
	}
	s.startFinalizing(id)
	return model.Item{}, nil
}

func (s *Store) startFinalizing(id string) *atomic.Int64 {
	if s.finalizing == nil {
		s.finalizing = make(map[string]*atomic.Int64)
	}
	verified := new(atomic.Int64)
	s.finalizing[id] = verified
	return verified
}

func (s *Store) finishFinalizing(id string) {
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	delete(s.finalizing, id)
}

func (s *Store) cleanupStaleUploadSessionsUnlocked() {
	now := time.Now()
	if now.Sub(s.lastSessionSweep) < time.Hour {
		return
	}
	s.lastSessionSweep = now
	cutoff := now.Add(-uploadSessionStale)
	for _, root := range []string{uploadSessionsRoot(s.dataDir), s.receiptDir()} {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			id := e.Name()
			if e.IsDir() {
				if root != uploadSessionsRoot(s.dataDir) || !validSessionID(id) || s.finalizing[id] != nil || len(s.writers[id]) > 0 {
					continue
				}
			} else if root != s.receiptDir() || filepath.Ext(id) != ".json" || !validSessionID(id[:len(id)-5]) {
				continue
			}
			if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
				_ = os.RemoveAll(filepath.Join(root, id))
			}
		}
	}
}
