package platform

import (
	"github.com/lucideproxy/opendesk/host/internal/media"
	mediawindows "github.com/lucideproxy/opendesk/host/internal/media/windows"
)

func (native) ScreenSource() (media.Source, error) { return mediawindows.NewScreenSource(), nil }

func (native) PatternSource() (media.Source, error) { return mediawindows.NewPatternSource(), nil }
