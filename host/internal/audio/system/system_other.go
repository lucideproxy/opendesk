//go:build !darwin && !windows

package system

import (
	"errors"

	"github.com/lucideproxy/opendesk/host/internal/audio"
)

func Sound() (audio.Source, error) { return nil, errors.ErrUnsupported }
