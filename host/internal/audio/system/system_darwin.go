package system

import (
	"github.com/lucideproxy/opendesk/host/internal/audio"
	audiodarwin "github.com/lucideproxy/opendesk/host/internal/audio/darwin"
)

func Sound() (audio.Source, error) { return audiodarwin.Source{}, nil }
