package system

import (
	"github.com/lucideproxy/opendesk/host/internal/audio"
	audiowindows "github.com/lucideproxy/opendesk/host/internal/audio/windows"
)

func Sound() (audio.Source, error) { return audiowindows.Source{}, nil }
