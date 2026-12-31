package platform

import (
	"context"
	"errors"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
)

func (native) Gamepad(context.Context, gamepad.Layout) (gamepad.Controller, error) {
	return nil, errors.ErrUnsupported
}
