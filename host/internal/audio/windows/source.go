//go:build windows

package windows

import (
	"context"
	"errors"
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

type Source struct{}

var _ audio.Source = Source{}

func (Source) Capture(ctx context.Context, deliver func(audio.Block)) error {
	leave, err := win32.EnterApartment()
	if err != nil {
		return err
	}
	defer leave()
	devices, err := findDevices()
	if err != nil {
		return err
	}
	defer devices.release()
	return followOutput(ctx, devices, deliver)
}

func followOutput(ctx context.Context, devices *devices, deliver func(audio.Block)) error {
	for ctx.Err() == nil {
		if err := captureOutput(ctx, devices, deliver); !errors.Is(err, audio.ErrMoved) {
			return err
		}
	}
	return nil
}

func captureOutput(ctx context.Context, devices *devices, deliver func(audio.Block)) (err error) {
	output, err := devices.output()
	if err != nil {
		return err
	}
	defer output.release()
	loopback, err := openLoopback(output, devices)
	if err != nil {
		return fmt.Errorf("listen to the computer's speakers: %w", err)
	}
	defer func() { err = errors.Join(err, loopback.close()) }()
	return audio.Poll(ctx, loopback, deliver)
}
