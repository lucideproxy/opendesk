package app

import (
	"errors"
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/audio/system"
	"github.com/lucideproxy/opendesk/host/internal/audio/tone"
)

func openSystemSound() (audio.Source, error) { return system.Sound() }

func (h *Host) shareRequestedSound() error {
	source, err := h.openRequestedSound()
	if err != nil {
		return fmt.Errorf("share the sound of this computer: %w", err)
	}
	if h.sound = source; source != nil {
		h.options.Log.Info("viewers may turn on the sound of this computer", "sound", h.options.Sound)
	}
	return nil
}

func (h *Host) openRequestedSound() (audio.Source, error) {
	switch h.options.Sound {
	case SoundSystem:
		return h.systemSound()
	case SoundTone:
		return tone.Source{}, nil
	default:
		return nil, nil
	}
}

func (h *Host) findSoundSharing() {
	if h.options.Sound != SoundAsSaved {
		return
	}
	source, err := h.systemSound()
	if errors.Is(err, errors.ErrUnsupported) {
		return
	}
	if err != nil {
		h.showSoundProblem(err)
		return
	}
	h.shareable = source
	enabled, err := h.vault.SoundSharing()
	h.useSoundSharing(enabled, err)
}

func (h *Host) setSoundSharing(enabled bool) {
	if h.shareable != nil {
		h.useSoundSharing(enabled, h.vault.SetSoundSharing(enabled))
	}
}

func (h *Host) useSoundSharing(enabled bool, storageFailure error) {
	if enabled != (h.sound != nil) {
		h.sound = nil
		if enabled {
			h.sound = h.shareable
		}
		if h.connection != nil {
			h.connection.manager.ShareSound(h.sound)
		}
		h.options.Log.Info("changed whether viewers may turn on the sound of this computer", "allowed", enabled)
	}
	if storageFailure != nil {
		storageFailure = fmt.Errorf("the sound setting isn't saved: %w", storageFailure)
	}
	h.board.change(func(v *view) {
		v.canShareSound, v.soundSharing, v.problems[topicSoundSetting] = true, enabled, storageFailure
	})
}

func (h *Host) showSoundProblem(err error) {
	if err != nil {
		err = fmt.Errorf("the sound can't be shared: %w", err)
	}
	h.board.report(topicSound, err)
}
