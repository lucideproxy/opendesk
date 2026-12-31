//go:build windows

package windows

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/gamepad/vigem"
)

const waitSlice = 10 * time.Millisecond

type bus struct {
	lock       sync.Mutex
	device     windows.Handle
	finished   windows.Handle
	overlapped windows.Overlapped
}

func openBus(path string) (*bus, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("read the controller driver's path: %w", err)
	}
	const access = windows.GENERIC_READ | windows.GENERIC_WRITE
	const sharing = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE
	device, err := windows.CreateFile(name, access, sharing, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, fmt.Errorf("open the controller driver: %w", err)
	}
	finished, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("create an event: %w", err), windows.CloseHandle(device))
	}
	return &bus{device: device, finished: finished}, nil
}

func (b *bus) Send(ctx context.Context, command uint32, request []byte) error {
	b.lock.Lock()
	defer b.lock.Unlock()
	b.overlapped = windows.Overlapped{HEvent: b.finished}
	var returned uint32
	err := windows.DeviceIoControl(b.device, command, &request[0], uint32(len(request)), nil, 0, &returned, &b.overlapped)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		err = b.wait(ctx)
	}
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return fmt.Errorf("%w: %w", vigem.ErrInvalidParameter, err)
	}
	return err
}

func (b *bus) wait(ctx context.Context) error {
	var interrupted error
	for interrupted == nil {
		event, err := windows.WaitForSingleObject(b.finished, uint32(waitSlice.Milliseconds()))
		if err != nil {
			interrupted = fmt.Errorf("wait for the controller driver: %w", err)
		} else if event == windows.WAIT_OBJECT_0 {
			break
		} else {
			interrupted = ctx.Err()
		}
	}
	if interrupted != nil {
		if err := windows.CancelIoEx(b.device, &b.overlapped); err != nil && !errors.Is(err, windows.ERROR_NOT_FOUND) {
			interrupted = errors.Join(interrupted, fmt.Errorf("cancel a controller request: %w", err))
		}
	}
	var returned uint32
	err := windows.GetOverlappedResult(b.device, &b.overlapped, &returned, true)
	if interrupted != nil && err != nil {
		return interrupted
	}
	return err
}

func (b *bus) Close() error {
	b.lock.Lock()
	defer b.lock.Unlock()
	return errors.Join(windows.CloseHandle(b.device), windows.CloseHandle(b.finished))
}
