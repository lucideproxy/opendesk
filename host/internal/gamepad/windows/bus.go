//go:build windows

package windows

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/gamepad/vigem"
)

const waitSlice = 10 * time.Millisecond

type bus struct {
	lock       sync.Mutex
	retiring   bool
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
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.retiring {
		return errors.New("the controller driver is closing")
	}
	b.overlapped = windows.Overlapped{HEvent: b.finished}
	var returned uint32
	err := windows.DeviceIoControl(b.device, command, &request[0], uint32(len(request)), nil, 0, &returned, &b.overlapped)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		err = b.wait(ctx, request)
	}
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return fmt.Errorf("%w: %w", vigem.ErrInvalidParameter, err)
	}
	return err
}

func (b *bus) wait(ctx context.Context, request []byte) error {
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
		b.retiring = true
		go b.retire(request)
		return interrupted
	}
	var returned uint32
	err := windows.GetOverlappedResult(b.device, &b.overlapped, &returned, false)
	runtime.KeepAlive(request)
	return err
}

func (b *bus) retire(request []byte) {
	err := windows.CancelIoEx(b.device, &b.overlapped)
	if err != nil && !errors.Is(err, windows.ERROR_NOT_FOUND) {
		slog.Warn("could not cancel a controller request", "error", err)
	}
	var returned uint32
	err = windows.GetOverlappedResult(b.device, &b.overlapped, &returned, true)
	runtime.KeepAlive(request)
	if err != nil && !errors.Is(err, windows.ERROR_OPERATION_ABORTED) {
		slog.Debug("the last controller request failed", "error", err)
	}
	if err := b.release(); err != nil {
		slog.Warn("could not close the controller driver", "error", err)
	}
}

func (b *bus) Close() error {
	b.lock.Lock()
	defer b.lock.Unlock()
	if b.retiring {
		return nil
	}
	b.retiring = true
	return b.release()
}

func (b *bus) release() error {
	return errors.Join(windows.CloseHandle(b.device), windows.CloseHandle(b.finished))
}
