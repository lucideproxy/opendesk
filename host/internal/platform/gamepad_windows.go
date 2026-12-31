package platform

import (
	"context"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	gamepadwindows "github.com/lucideproxy/opendesk/host/internal/gamepad/windows"
)

func (native) Gamepad(ctx context.Context, layout gamepad.Layout) (gamepad.Controller, error) {
	return gamepadwindows.Open(ctx, layout)
}
