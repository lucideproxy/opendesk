package upkeep

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/lucideproxy/opendesk/host/internal/config"
)

type record struct {
	Automatic bool   `json:"automatic,omitempty"`
	Attempted string `json:"attempted,omitempty"`
}

func (k *Keeper) recordPath() string { return filepath.Join(string(k.config.Folder), "updates.json") }

func (k *Keeper) load() {
	var saved record
	err := config.ReadFile(k.recordPath(), &saved)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		k.config.Log.Warn("could not read the update setting", "error", err)
		k.unsaved = fmt.Errorf("the update setting can't be read: %w", err)
		return
	}
	k.saved = saved
}

func (k *Keeper) save() {
	k.unsaved = nil
	if err := config.WriteFile(k.recordPath(), k.saved); err != nil {
		k.config.Log.Error("could not save the update setting", "error", err)
		k.unsaved = fmt.Errorf("the update setting isn't saved: %w", err)
	}
}
