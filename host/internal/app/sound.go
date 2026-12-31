package app

import (
	"errors"
	"fmt"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/audio/system"
	"github.com/lucideproxy/opendesk/host/internal/audio/tone"
	"github.com/lucideproxy/opendesk/host/internal/session"
)

type soundSharing struct {
	lock     sync.Mutex
	source   audio.Source
	shared   *session.SharedSound
	revision int
	unsaved  bool
}

func (s *soundSharing) current() *session.SharedSound {
	s.lock.Lock()
	defer s.lock.Unlock()
	return s.shared
}

func (s *soundSharing) isOffered() bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	return s.source != nil
}

func (s *soundSharing) isUnsaved() bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	return s.unsaved
}

func (s *soundSharing) use(enabled bool) (changed bool) {
	switch {
	case enabled == (s.shared != nil):
		return false
	case enabled:
		s.shared = session.NewSharedSound(s.source)
	default:
		s.shared.Stop()
		s.shared = nil
	}
	return true
}

func openSystemSound() (audio.Source, error) { return system.Sound() }

func (h *Host) shareRequestedSound() error {
	source, err := h.openRequestedSound()
	if err != nil {
		return fmt.Errorf("share the sound of this computer: %w", err)
	}
	if source != nil {
		h.sound.shared = session.NewSharedSound(source)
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
	if h.options.Sound != SoundAsSaved || h.sound.isOffered() {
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
	enabled, err := h.vault.SoundSharing()
	if err != nil {
		enabled, err = false, fmt.Errorf("the sound setting can't be read: %w", err)
	}
	h.sound.lock.Lock()
	defer h.sound.lock.Unlock()
	h.sound.source = source
	h.sound.use(enabled)
	h.board.change(func(v *view) {
		v.canShareSound, v.soundSharing, v.problems[topicSoundSetting] = true, enabled, err
	})
}

func (h *Host) setSoundSharing(enabled bool) {
	h.sound.lock.Lock()
	defer h.sound.lock.Unlock()
	if h.sound.source == nil {
		return
	}
	if enabled && h.sound.shared == nil && h.board.isConnected() {
		h.options.Log.Warn("ignored turning on sound sharing because a viewer is connected")
		return
	}
	if h.sound.use(enabled) {
		h.options.Log.Info("changed whether viewers may turn on the sound of this computer", "allowed", enabled)
	}
	h.board.change(func(v *view) { v.soundSharing = enabled })
	h.askToSaveSound()
}

func (h *Host) saveSoundAgain() {
	h.sound.lock.Lock()
	defer h.sound.lock.Unlock()
	if h.sound.source != nil {
		h.askToSaveSound()
	}
}

func (h *Host) askToSaveSound() {
	h.sound.unsaved = true
	h.sound.revision++
	select {
	case h.soundChanged <- struct{}{}:
	default:
	}
}

func (h *Host) applySoundSharing() {
	shared := h.sound.current()
	if current := h.connection.Load(); current != nil && current.sound != shared {
		current.sound = shared
		current.manager.ShareSound(shared)
	}
	h.saveSoundSharing()
}

func (h *Host) saveSoundSharing() {
	h.sound.lock.Lock()
	enabled, revision := h.sound.shared != nil, h.sound.revision
	h.sound.lock.Unlock()
	err := h.storeSound(h.vault, enabled)
	if err != nil {
		h.options.Log.Error("could not save the sound setting", "error", err)
		err = fmt.Errorf("the sound setting isn't saved: %w", err)
	}
	h.sound.lock.Lock()
	defer h.sound.lock.Unlock()
	if h.sound.revision == revision {
		h.sound.unsaved = err != nil
		h.board.report(topicSoundSetting, err)
	}
}

func (h *Host) saveSoundBeforeStopping() {
	if h.sound.isUnsaved() {
		h.saveSoundSharing()
	}
}

func (h *Host) showSoundProblem(err error) {
	if err != nil {
		err = fmt.Errorf("the sound can't be shared: %w", err)
	}
	h.board.report(topicSound, err)
}
