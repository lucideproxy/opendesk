package platform

import (
	"github.com/lucideproxy/opendesk/host/internal/input"
	inputwindows "github.com/lucideproxy/opendesk/host/internal/input/windows"
)

func (native) Injector() (input.Injector, error) { return inputwindows.New() }
