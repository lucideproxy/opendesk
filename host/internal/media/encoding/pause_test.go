package encoding

import (
	"testing"
	"time"
)

func BenchmarkPauseBetweenPolls(b *testing.B) {
	deadline := time.Now().Add(time.Hour)
	for b.Loop() {
		if !pauseUntil(deadline) {
			b.Fatal("the deadline passed")
		}
	}
}
