package app

import (
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/audio/system"
	"github.com/lucideproxy/opendesk/host/internal/audio/tone"
)

func (h *Host) shareSound() error {
	source, err := openSound(h.options.Sound)
	if err != nil {
		return fmt.Errorf("share the sound of this computer: %w", err)
	}
	if h.sound = source; source != nil {
		h.options.Log.Info("viewers may turn on the sound of this computer", "sound", h.options.Sound)
	}
	return nil
}

func openSound(kind SoundKind) (audio.Source, error) {
	switch kind {
	case SoundSystem:
		return system.Sound()
	case SoundTone:
		return tone.Source{}, nil
	default:
		return nil, nil
	}
}
