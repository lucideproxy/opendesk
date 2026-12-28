//go:build windows

package windows

import (
	"fmt"
	"os"
	"testing"

	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
)

func TestMain(m *testing.M) {
	if os.Getenv(secondProcess) != "" {
		os.Exit(runAsSecondProcess())
	}
	if err := displaywindows.UsePhysicalPixels(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
