package system

import (
	"errors"
	"runtime"
	"testing"
)

func TestSoundIsOnlyOfferedWhereItWorks(t *testing.T) {
	source, err := Sound()
	switch runtime.GOOS {
	case "darwin", "windows":
		if err != nil || source == nil {
			t.Fatalf("got %v, %v", source, err)
		}
	default:
		if !errors.Is(err, errors.ErrUnsupported) || source != nil {
			t.Fatalf("got %v, %v", source, err)
		}
	}
}
