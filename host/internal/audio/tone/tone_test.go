package tone

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/audio"
)

func TestTheToneKeepsUpWithTheClockAndStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 1005*time.Millisecond)
		defer cancel()
		var heard []float32
		if err := (Source{}).Capture(ctx, func(block audio.Block) { heard = append(heard, block.Samples...) }); err != nil {
			t.Fatal(err)
		}
		want := Samples(0, audio.SampleRate)
		if len(heard) != len(want) {
			t.Fatalf("%d samples, want %d", len(heard), len(want))
		}
		for index := range want {
			if heard[index] != want[index] {
				t.Fatalf("sample %d is %v, want %v", index, heard[index], want[index])
			}
		}
	})
}
