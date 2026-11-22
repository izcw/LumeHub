package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Only these two site preferences are read from historical account files.
type AvatarDefaults struct {
	GuestAvatarURL            string
	LoggedInFallbackAvatarURL string
}

func (s *Store) ReadAvatarDefaults() (AvatarDefaults, error) {
	var defaults AvatarDefaults
	raw, err := os.ReadFile(filepath.Join(s.dataDir, "accounts.json"))
	if errors.Is(err, os.ErrNotExist) {
		return defaults, nil // New installations use the bundled frontend avatars.
	}
	if err == nil {
		err = json.Unmarshal(raw, &defaults)
		if defaults.LoggedInFallbackAvatarURL == "/resource/system/user-default.svg" {
			if _, statErr := os.Stat(filepath.Join(s.dataDir, "system", "resource", "user-default.svg")); errors.Is(statErr, os.ErrNotExist) {
				defaults.LoggedInFallbackAvatarURL = ""
			}
		}
	}
	return defaults, err
}
