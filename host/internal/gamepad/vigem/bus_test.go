package vigem

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
)

type fakeBus struct {
	sent    []string
	refuses map[string]error
	closed  bool
}

func (f *fakeBus) Send(ctx context.Context, command uint32, request []byte) error {
	if _, limited := ctx.Deadline(); !limited {
		return errors.New("a request has no time limit")
	}
	entry := fmt.Sprintf("%x %s", command, hex.EncodeToString(request))
	f.sent = append(f.sent, entry)
	return f.refuses[entry]
}

func (f *fakeBus) Close() error {
	f.closed = true
	return nil
}

func (f *fakeBus) expect(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(f.sent, want) {
		t.Fatalf("sent %q, want %q", f.sent, want)
	}
	f.sent = nil
}

const (
	plugFirstXbox  = "2aa004 10000000010000000000000000000000"
	plugSecondXbox = "2aa004 10000000020000000000000000000000"
	waitFirst      = "2aa010 0800000001000000"
	waitSecond     = "2aa010 0800000002000000"
	unplugFirst    = "2aa008 0800000001000000"
	unplugSecond   = "2aa008 0800000002000000"
)

func TestCancelledSessionCannotSendInput(t *testing.T) {
	bus := &fakeBus{}
	controller, err := PlugIn(t.Context(), bus, gamepad.Xbox)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := controller.Update(ctx, gamepad.State{Buttons: gamepad.ButtonSouth}); !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected result after cancellation: %v", err)
	}
	if err := controller.Close(); err != nil {
		t.Fatal(err)
	}
	bus.expect(t, plugFirstXbox, waitFirst, unplugFirst)
}

func TestAnXboxControllerTakesTheFirstFreeSlot(t *testing.T) {
	bus := &fakeBus{refuses: map[string]error{plugFirstXbox: fmt.Errorf("taken: %w", ErrInvalidParameter)}}
	controller, err := PlugIn(t.Context(), bus, gamepad.Xbox)
	if err != nil {
		t.Fatal(err)
	}
	bus.expect(t, plugFirstXbox, plugSecondXbox, waitSecond)
	state := gamepad.State{Buttons: gamepad.ButtonSouth, LeftTrigger: 255, LeftX: 32767, LeftY: -32767}
	if err := controller.Update(t.Context(), state); err != nil {
		t.Fatal(err)
	}
	bus.expect(t, "2aa808 14000000020000000010ff00ff7fff7f00000000")
	if err := controller.Close(); err != nil {
		t.Fatal(err)
	}
	bus.expect(t, unplugSecond)
	if !bus.closed {
		t.Fatal("the driver stayed open")
	}
}

func TestAPlayStationControllerSendsItsOwnReport(t *testing.T) {
	bus := &fakeBus{}
	controller, err := PlugIn(t.Context(), bus, gamepad.PlayStation)
	if err != nil {
		t.Fatal(err)
	}
	bus.expect(t, "2aa004 10000000010000000200000000000000", waitFirst)
	if err := controller.Update(t.Context(), gamepad.State{}); err != nil {
		t.Fatal(err)
	}
	bus.expect(t, "2aa80c 140000000100000080808080080000000000"+"0000")
}

func TestADriverThatCannotReportReadinessStillWorks(t *testing.T) {
	bus := &fakeBus{refuses: map[string]error{waitFirst: ErrInvalidParameter}}
	if _, err := PlugIn(t.Context(), bus, gamepad.Xbox); err != nil {
		t.Fatal(err)
	}
	bus.expect(t, plugFirstXbox, waitFirst)
}

func TestAControllerThatNeverGetsReadyIsUnplugged(t *testing.T) {
	stuck := errors.New("stuck")
	bus := &fakeBus{refuses: map[string]error{waitFirst: stuck}}
	if _, err := PlugIn(t.Context(), bus, gamepad.Xbox); !errors.Is(err, stuck) {
		t.Fatalf("got %v", err)
	}
	bus.expect(t, plugFirstXbox, waitFirst, unplugFirst)
}

func TestTheSearchForASlotIsBounded(t *testing.T) {
	bus := &fakeBus{refuses: map[string]error{}}
	for slot := range maxSlots + 1 {
		bus.refuses[fmt.Sprintf("2aa004 10000000%02x0000000000000000000000", slot)] = ErrInvalidParameter
	}
	if _, err := PlugIn(t.Context(), bus, gamepad.Xbox); !errors.Is(err, errNoSlot) {
		t.Fatalf("got %v", err)
	}
	if len(bus.sent) != maxSlots {
		t.Fatalf("tried %d slots", len(bus.sent))
	}
}

func TestTheVersionIsChecked(t *testing.T) {
	const check = "2aa00c 0800000001000000"
	other := errors.New("another version")
	bus := &fakeBus{refuses: map[string]error{check: other}}
	if err := CheckVersion(t.Context(), bus); !errors.Is(err, other) {
		t.Fatalf("got %v", err)
	}
	bus.expect(t, check)
}
