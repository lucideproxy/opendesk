package session

import (
	"errors"
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

func attached(t *testing.T) (*remoteInput, *fakeInjector, *[]error) {
	t.Helper()
	var reports []error
	injector := &fakeInjector{}
	remote := newRemoteInput(func(err error) { reports = append(reports, err) })
	if err := remote.attach(injector); err != nil {
		t.Fatal(err)
	}
	remote.allow()
	return remote, injector, &reports
}

func expectEvents(t *testing.T, injector *fakeInjector, want ...string) {
	t.Helper()
	if got := injector.recorded(); !slices.Equal(got, want) {
		t.Fatalf("injected %q, want %q", got, want)
	}
}

func TestKeyRepeatReachesTheInjector(t *testing.T) {
	remote, injector, _ := attached(t)
	for _, down := range []bool{true, true, true, false, false} {
		remote.handleControl(protocol.Key{Code: "KeyA", Down: down})
	}
	expectEvents(t, injector, "key KeyA true", "key KeyA true", "key KeyA true", "key KeyA false")
}

func TestReleaseLetsGoAndInputKeepsWorking(t *testing.T) {
	remote, injector, _ := attached(t)
	remote.handleControl(protocol.Key{Code: "ShiftLeft", Down: true})
	remote.handleControl(protocol.Key{Code: "KeyA", Down: true})
	remote.handleControl(protocol.Button{Button: 0, Down: true})
	remote.handleControl(protocol.Release{})
	remote.handleControl(protocol.Release{})
	if injector.isClosed() {
		t.Fatal("release closed the injector")
	}
	remote.handleControl(protocol.Key{Code: "KeyB", Down: true})
	expectEvents(t, injector,
		"key ShiftLeft true", "key KeyA true", "button 0 true",
		"button 0 false", "key KeyA false", "key ShiftLeft false", "key KeyB true")
}

func TestStopReleasesClosesAndIgnoresLaterInput(t *testing.T) {
	remote, injector, _ := attached(t)
	remote.handleControl(protocol.Key{Code: "KeyA", Down: true})
	remote.handleControl(protocol.Button{Button: 2, Down: true})
	if err := errors.Join(remote.stop(), remote.stop()); err != nil {
		t.Fatal(err)
	}
	remote.handleControl(protocol.Key{Code: "KeyB", Down: true})
	remote.handlePointer(protocol.AbsolutePointer{Sequence: 1})
	expectEvents(t, injector, "key KeyA true", "button 2 true", "button 2 false", "key KeyA false")
	if !injector.isClosed() {
		t.Fatal("the injector stayed open")
	}
	late := &fakeInjector{}
	if err := remote.attach(late); err != nil || !late.isClosed() {
		t.Fatal("an injector that arrived after the end was not closed")
	}
}

func TestPointerPacketsApplyInOrder(t *testing.T) {
	remote, injector, _ := attached(t)
	remote.handlePointer(protocol.AbsolutePointer{Sequence: 0xffffffff, Position: protocol.Position{X: 0, Y: 65535}})
	remote.handlePointer(protocol.RelativePointer{Sequence: 1, TotalX: 10, TotalY: -4})
	remote.handlePointer(protocol.RelativePointer{Sequence: 0, TotalX: 7, TotalY: -2})
	remote.handlePointer(protocol.RelativePointer{Sequence: 1, TotalX: 99, TotalY: 99})
	remote.handlePointer(protocol.RelativePointer{Sequence: 5, TotalX: 12, TotalY: -9})
	expectEvents(t, injector, "move to 0.000 1.000", "move by 10 -4", "move by 2 -5")
}

func TestRelativeTotalsWrap(t *testing.T) {
	remote, injector, _ := attached(t)
	remote.handlePointer(protocol.RelativePointer{Sequence: 1, TotalX: 1<<31 - 1, TotalY: 0})
	remote.handlePointer(protocol.RelativePointer{Sequence: 2, TotalX: -1 << 31, TotalY: 0})
	if events := injector.recorded(); events[1] != "move by 1 0" {
		t.Fatalf("injected %q", events)
	}
}

func TestClicksMoveFirst(t *testing.T) {
	remote, injector, _ := attached(t)
	remote.handleControl(protocol.Button{Button: 0, Down: true, X: new(uint16(65535)), Y: new(uint16(0))})
	remote.handleControl(protocol.Button{Button: 0, Down: false})
	remote.handleControl(protocol.Button{Button: 1, Down: false})
	remote.handleControl(protocol.Wheel{DX: 1.5, DY: -120})
	expectEvents(t, injector, "move to 1.000 0.000", "button 0 true", "button 0 false", "wheel 1.5 -120.0")
}

func TestInjectorErrorsAreReported(t *testing.T) {
	remote, injector, reports := attached(t)
	injector.failWith(input.ErrPermission)
	remote.handleControl(protocol.Key{Code: "KeyA", Down: true})
	injector.failWith(nil)
	remote.handleControl(protocol.Key{Code: "KeyA", Down: false})
	expectEvents(t, injector)
	if len(*reports) != 2 || !errors.Is((*reports)[0], input.ErrPermission) || (*reports)[1] != nil {
		t.Fatalf("reported %v", *reports)
	}
}

func TestTextIsPassedOnAsWritten(t *testing.T) {
	remote, injector, _ := attached(t)
	remote.handleControl(protocol.Text{Text: "Zoë 👋🏽"})
	expectEvents(t, injector, "text Zoë 👋🏽")
}
