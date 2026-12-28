package platform

import (
	"errors"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

func (native) VirtualMonitor() (display.Opener, error) { return nil, errors.ErrUnsupported }
