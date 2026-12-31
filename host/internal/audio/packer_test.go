package audio_test

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/pion/opus"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/audio/tone"
)

const packetMoments = 960

type listener struct {
	t       *testing.T
	packer  *audio.Packer
	now     time.Time
	packets []audio.Packet
}

func newListener(t *testing.T) *listener {
	t.Helper()
	packer, err := audio.NewPacker()
	if err != nil {
		t.Fatal(err)
	}
	return &listener{t: t, packer: packer, now: time.Now()}
}

func (l *listener) hear(samples []float32) []audio.Packet {
	l.t.Helper()
	before := len(l.packets)
	l.now = l.now.Add(audio.DurationOf(len(samples) / audio.Channels))
	err := l.packer.Add(l.t.Context(), audio.Block{Samples: samples, EndedAt: l.now}, func(packet audio.Packet) error {
		l.packets = append(l.packets, packet)
		return nil
	})
	if err != nil {
		l.t.Fatal(err)
	}
	return l.packets[before:]
}

func (l *listener) decode() []float32 {
	l.t.Helper()
	decoder, err := opus.NewDecoderWithOutput(audio.SampleRate, audio.Channels)
	if err != nil {
		l.t.Fatal(err)
	}
	var decoded []float32
	for _, packet := range l.packets {
		samples := make([]float32, packetMoments*audio.Channels)
		if _, err := decoder.DecodeToFloat32(packet.Data, samples); err != nil {
			l.t.Fatal(err)
		}
		decoded = append(decoded, samples...)
	}
	return decoded
}

func strength(samples []float32, channel, hertz int) float64 {
	var real, imaginary float64
	moments := len(samples) / audio.Channels
	for moment := range moments {
		phase := 2 * math.Pi * float64(hertz) * float64(moment) / audio.SampleRate
		value := float64(samples[moment*audio.Channels+channel])
		real += value * math.Cos(phase)
		imaginary += value * math.Sin(phase)
	}
	return 2 * math.Hypot(real, imaginary) / float64(moments)
}

func silence(moments int) []float32 { return make([]float32, moments*audio.Channels) }

func TestStereoSurvivesUnevenBlocks(t *testing.T) {
	heard := newListener(t)
	for from, sizes := 0, []int{441, 1, 1500, 480, 960, 37}; from < audio.SampleRate; {
		size := sizes[from%len(sizes)]
		heard.hear(tone.Samples(from, size))
		from += size
	}
	for index, packet := range heard.packets {
		if packet.Timestamp != uint32(index*packetMoments) || packet.Resumed != (index == 0) {
			t.Fatalf("packet %d has time %d, resumed %v", index, packet.Timestamp, packet.Resumed)
		}
	}
	decoded := heard.decode()
	settled := decoded[len(decoded)-audio.SampleRate/2*audio.Channels:]
	for channel, expected := range [][2]int{{tone.LeftHz, tone.RightHz}, {tone.RightHz, tone.LeftHz}} {
		own, other := strength(settled, channel, expected[0]), strength(settled, channel, expected[1])
		if math.Abs(own-0.2) > 0.02 || other > 0.01 {
			t.Errorf("channel %d has %.3f of its own tone and %.3f of the other", channel, own, other)
		}
	}
}

func TestSilenceIsNotSentAndSoundReturnsOnTime(t *testing.T) {
	heard := newListener(t)
	if packets := heard.hear(silence(20 * packetMoments)); len(packets) != 0 {
		t.Fatalf("%d packets of silence were sent before any sound", len(packets))
	}
	heard.hear(tone.Samples(0, packetMoments))
	if packets := heard.hear(silence(100 * packetMoments)); len(packets) != 10 {
		t.Fatalf("%d packets of silence were sent after the sound", len(packets))
	}
	packets := heard.hear(tone.Samples(0, 2*packetMoments))
	if len(packets) != 2 || !packets[0].Resumed || packets[1].Resumed || packets[0].Timestamp != 121*packetMoments {
		t.Fatalf("the sound returned as %+v", packets)
	}
}

func TestTimeKeepsRunningWhileNothingIsCaptured(t *testing.T) {
	heard := newListener(t)
	heard.hear(tone.Samples(0, packetMoments+100))
	heard.now = heard.now.Add(2 * time.Second)
	packets := heard.hear(tone.Samples(0, packetMoments))
	want := uint32(packetMoments + 100 + 2*audio.SampleRate)
	if len(packets) != 1 || !packets[0].Resumed || packets[0].Timestamp != want {
		t.Fatalf("got %+v, want one packet at %d", packets, want)
	}
}

func TestLateDeliveryIsNotAGap(t *testing.T) {
	heard := newListener(t)
	heard.hear(tone.Samples(0, packetMoments))
	heard.now = heard.now.Add(30 * time.Millisecond)
	packets := heard.hear(tone.Samples(packetMoments, packetMoments))
	if len(packets) != 1 || packets[0].Resumed || packets[0].Timestamp != packetMoments {
		t.Fatalf("got %+v", packets)
	}
}

func TestBrokenSamplesDoNotSpoilTheSoundAfterThem(t *testing.T) {
	heard := newListener(t)
	nan := float32(math.NaN())
	heard.hear(slices.Repeat([]float32{nan, float32(math.Inf(1)), 40, -40}, packetMoments/2))
	for from := 0; from < audio.SampleRate; from += packetMoments {
		heard.hear(tone.Samples(from, packetMoments))
	}
	decoded := heard.decode()
	settled := decoded[len(decoded)-audio.SampleRate/2*audio.Channels:]
	if own := strength(settled, 0, tone.LeftHz); math.Abs(own-0.2) > 0.02 {
		t.Fatalf("the tone came back at %.3f", own)
	}
}

func TestNothingIsPackedAfterCancellation(t *testing.T) {
	heard := newListener(t)
	ctx, cancel := context.WithCancel(t.Context())
	backlog := audio.Block{Samples: tone.Samples(0, 10*packetMoments), EndedAt: heard.now}
	packets := 0
	send := func(audio.Packet) error {
		if packets++; packets == 3 {
			cancel()
		}
		return nil
	}
	for range 2 {
		if err := heard.packer.Add(ctx, backlog, send); !errors.Is(err, context.Canceled) || packets != 3 {
			t.Fatalf("%d packets, %v", packets, err)
		}
	}
	heard.now = heard.now.Add(time.Second)
	resumed := heard.hear(tone.Samples(0, packetMoments))
	if len(resumed) != 1 || !resumed[0].Resumed || resumed[0].Timestamp < 10*packetMoments {
		t.Fatalf("resumed with %+v", resumed)
	}
}

func TestSoundFromBeforeCancellationIsNeverHeard(t *testing.T) {
	for name, moments := range map[string]int{"part of a packet": 100, "a backlog": 10*packetMoments + 100} {
		t.Run(name, func(t *testing.T) {
			heard := newListener(t)
			heard.hear(tone.Samples(0, packetMoments+200))
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			heard.now = heard.now.Add(audio.DurationOf(moments))
			canceled := audio.Block{Samples: tone.Samples(0, moments), EndedAt: heard.now}
			err := heard.packer.Add(ctx, canceled, func(audio.Packet) error {
				t.Error("sent sound after cancellation")
				return nil
			})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("got %v", err)
			}
			if early := heard.hear(silence(packetMoments - 1)); len(early) != 0 {
				t.Fatalf("%d packets hold sound from before the cancellation", len(early))
			}
			resumed := heard.hear(tone.Samples(0, 1))
			want := uint32(packetMoments + 200 + moments)
			if len(resumed) != 1 || !resumed[0].Resumed || resumed[0].Timestamp != want {
				t.Fatalf("resumed with %+v, want one packet at %d", resumed, want)
			}
		})
	}
}

func TestSoundCanceledWhileSendingIsDiscarded(t *testing.T) {
	heard := newListener(t)
	ctx, cancel := context.WithCancel(t.Context())
	block := audio.Block{Samples: tone.Samples(0, packetMoments+300), EndedAt: heard.now}
	err := heard.packer.Add(ctx, block, func(audio.Packet) error {
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	resumed := heard.hear(tone.Samples(0, packetMoments))
	if len(resumed) != 1 || !resumed[0].Resumed || resumed[0].Timestamp != packetMoments+300 {
		t.Fatalf("resumed with %+v", resumed)
	}
}
