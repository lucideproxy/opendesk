package platform

import (
	"errors"
	"fmt"
	"os"

	"github.com/lucideproxy/opendesk/host/internal/app/bundle"
	"github.com/lucideproxy/opendesk/host/internal/autostart"
	autostartwindows "github.com/lucideproxy/opendesk/host/internal/autostart/windows"
)

func (native) Autostart() (autostart.Setting, error) {
	packaged, err := bundle.Contains()
	if err != nil {
		return nil, err
	}
	if !packaged {
		return nil, fmt.Errorf("start at login needs the installed app: %w", errors.ErrUnsupported)
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("find this program: %w", err)
	}
	return autostartwindows.New(executable), nil
}
