//go:build windows

package windows

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/gamepad/vigem"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

var busInterface = win32.Identifier("96E42B22-F5E9-42F8-B043-ED0F932F014F")

func Open(ctx context.Context, layout gamepad.Layout) (gamepad.Controller, error) {
	driver, err := findBus(ctx)
	if err != nil {
		return nil, err
	}
	controller, err := vigem.PlugIn(ctx, driver, layout)
	if err != nil {
		return nil, errors.Join(err, driver.Close())
	}
	return controller, nil
}

func findBus(ctx context.Context) (*bus, error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &busInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil && !errors.Is(err, windows.ERROR_NO_SUCH_DEVICE_INTERFACE) {
		return nil, fmt.Errorf("look for a controller driver: %w", err)
	}
	if len(paths) == 0 {
		return nil, gamepad.ErrDriverMissing
	}
	var failures []error
	for _, path := range paths {
		driver, err := openBus(path)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if err := vigem.CheckVersion(ctx, driver); err != nil {
			failures = append(failures, err, driver.Close())
			continue
		}
		return driver, nil
	}
	return nil, errors.Join(failures...)
}
