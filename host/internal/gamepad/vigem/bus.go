package vigem

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
)

const (
	commandPlugIn            = 0x2aa004
	commandUnplug            = 0x2aa008
	commandCheckVersion      = 0x2aa00c
	commandWaitReady         = 0x2aa010
	commandXboxReport        = 0x2aa808
	commandPlayStationReport = 0x2aa80c

	interfaceVersion  = 1
	targetXbox        = 0
	targetPlayStation = 2

	maxSlots       = 16
	commandTimeout = time.Second
	readyTimeout   = 5 * time.Second
	sizeLength     = 4
)

var (
	ErrInvalidParameter = errors.New("the controller driver refused a parameter")
	errNoSlot           = errors.New("every virtual controller slot is taken")
)

type Bus interface {
	Send(ctx context.Context, command uint32, request []byte) error
	Close() error
}

type controller struct {
	bus     Bus
	slot    uint32
	command uint32
	report  func(gamepad.State) []byte
}

func CheckVersion(ctx context.Context, bus Bus) error {
	if err := send(ctx, bus, commandTimeout, commandCheckVersion, words(interfaceVersion)); err != nil {
		return fmt.Errorf("check the controller driver's version: %w", err)
	}
	return nil
}

func PlugIn(ctx context.Context, bus Bus, layout gamepad.Layout) (gamepad.Controller, error) {
	created := &controller{bus: bus, command: commandXboxReport, report: xboxReport}
	target := uint32(targetXbox)
	if layout == gamepad.PlayStation {
		created.command, created.report, target = commandPlayStationReport, playStationReport, targetPlayStation
	}
	if err := created.takeSlot(ctx, target); err != nil {
		return nil, err
	}
	err := send(ctx, bus, readyTimeout, commandWaitReady, words(created.slot))
	if err != nil && !errors.Is(err, ErrInvalidParameter) {
		return nil, errors.Join(fmt.Errorf("wait for the virtual controller: %w", err), created.unplug())
	}
	return created, nil
}

func (c *controller) takeSlot(ctx context.Context, target uint32) error {
	const usualVendorAndProduct = 0
	for slot := uint32(1); slot <= maxSlots; slot++ {
		err := send(ctx, c.bus, commandTimeout, commandPlugIn, words(slot, target, usualVendorAndProduct))
		if err == nil {
			c.slot = slot
			return nil
		}
		if !errors.Is(err, ErrInvalidParameter) {
			return fmt.Errorf("plug in a virtual controller: %w", err)
		}
	}
	return errNoSlot
}

func (c *controller) Update(ctx context.Context, state gamepad.State) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	request := append(words(c.slot), c.report(state)...)
	if err := send(ctx, c.bus, commandTimeout, c.command, request); err != nil {
		return fmt.Errorf("update the virtual controller: %w", err)
	}
	return nil
}

func (c *controller) Close() error { return errors.Join(c.unplug(), c.bus.Close()) }

func (c *controller) unplug() error {
	if err := send(context.Background(), c.bus, commandTimeout, commandUnplug, words(c.slot)); err != nil {
		return fmt.Errorf("unplug the virtual controller: %w", err)
	}
	return nil
}

func words(values ...uint32) []byte {
	var data []byte
	for _, value := range values {
		data = binary.LittleEndian.AppendUint32(data, value)
	}
	return data
}

func send(ctx context.Context, bus Bus, timeout time.Duration, command uint32, body []byte) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return bus.Send(ctx, command, append(words(uint32(sizeLength+len(body))), body...))
}
