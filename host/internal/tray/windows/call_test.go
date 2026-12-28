//go:build windows

package windows

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestTextGoesOnAfterANullCharacter(t *testing.T) {
	if got := windows.UTF16ToString(wideText("Studio\x00PC 🖥")); got != "Studio PC 🖥" {
		t.Errorf("Windows reads %q", got)
	}
}
