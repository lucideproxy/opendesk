package updates

import (
	"errors"
	"testing"
)

func TestInstallingOnLinuxIsUnsupported(t *testing.T) {
	if err := Install(t.Context(), ""); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("Linux install: %v", err)
	}
}
