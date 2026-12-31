package mediatest

import (
	"testing"
	"time"
)

func TestPacingFindsSkippedPicturesAndDelays(t *testing.T) {
	const interval = time.Second / 60
	started := time.Now()
	var deliveries []Delivery
	for index := range 101 {
		if index == 40 || index == 70 || index == 71 {
			continue
		}
		captured := started.Add(time.Duration(index)*interval + time.Duration(index%3)*time.Millisecond)
		took := 2 * time.Millisecond
		if index == 100 {
			took = 15 * time.Millisecond
		}
		deliveries = append(deliveries, Delivery{
			CapturedAt: captured, ArrivedAt: captured.Add(took + time.Millisecond), EncodeTime: took,
		})
	}
	measured := PacingOf(deliveries)
	if measured.Skipped != 3 {
		t.Errorf("found %d skipped pictures, want 3", measured.Skipped)
	}
	if want := (Spread{2 * time.Millisecond, 2 * time.Millisecond, 2 * time.Millisecond, 15 * time.Millisecond}); measured.Encode != want {
		t.Errorf("encoding took %v, want %v", measured.Encode, want)
	}
	if measured.Age.Median != 3*time.Millisecond || measured.Age.Worst != 16*time.Millisecond {
		t.Errorf("the pictures were %v old", measured.Age)
	}
	if empty := PacingOf(nil); empty != (Pacing{}) {
		t.Errorf("nothing is measured as %+v", empty)
	}
}
