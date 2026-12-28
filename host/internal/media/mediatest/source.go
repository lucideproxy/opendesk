package mediatest

import (
	"errors"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

func Start(t *testing.T, source media.Source, config media.Config) *Recorder {
	t.Helper()
	recorded := &Recorder{}
	if err := source.Start(t.Context(), config, recorded.Deliver); err != nil {
		t.Fatal(err)
	}
	return recorded
}

func MustClose(t *testing.T, source media.Source) {
	t.Helper()
	if err := source.Close(); err != nil {
		t.Error(err)
	}
}

func AssertNoFailure(t *testing.T, source media.Source) {
	t.Helper()
	select {
	case err := <-source.Failed():
		t.Fatalf("unexpected failure: %v", err)
	default:
	}
}

func AssertFailure(t *testing.T, source media.Source, want error) {
	t.Helper()
	select {
	case err := <-source.Failed():
		if !errors.Is(err, want) {
			t.Fatalf("failed with %v, want %v", err, want)
		}
	default:
		t.Fatal("no failure was reported")
	}
	AssertNoFailure(t, source)
}
