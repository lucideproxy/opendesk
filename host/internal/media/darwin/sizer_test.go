//go:build darwin

package darwin

import (
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

var (
	retina    = media.Size{Width: 3326, Height: 2160}
	automatic = sizeLimit{size: media.Size{Width: 3840, Height: 2160}}
)

func sizeOf(sizes *sizer) media.Size {
	wanted := sizes.demand()
	return fit(retina, wanted.limit, wanted.area)
}

func sizeFor(kbps, fps int) media.Size {
	return sizeOf(newSizer(rate{kbps: kbps, fps: fps}, automatic))
}

func TestSizesForBitrates(t *testing.T) {
	cases := []struct {
		kbps, fps int
		want      media.Size
	}{
		{2000, 60, media.Size{Width: 1518, Height: 986}},
		{4000, 60, media.Size{Width: 1786, Height: 1160}},
		{6000, 60, media.Size{Width: 1786, Height: 1160}},
		{10000, 60, media.Size{Width: 2526, Height: 1640}},
		{20000, 60, media.Size{Width: 2526, Height: 1640}},
		{20000, 30, retina},
	}
	for _, test := range cases {
		if got := sizeFor(test.kbps, test.fps); got != test.want {
			t.Errorf("%d kbps at %d fps gives %v, want %v", test.kbps, test.fps, got, test.want)
		}
	}
}

func review(sizes *sizer, start time.Time, length time.Duration, kbps func(step int) int) time.Time {
	now := start
	for step := 0; now.Before(start.Add(length)); step++ {
		sizes.setRate(rate{kbps: kbps(step), fps: sizes.rate.fps})
		sizes.review(now)
		now = now.Add(sizeReviewInterval)
	}
	return now
}

func steady(kbps int) func(int) int { return func(int) int { return kbps } }

func TestBitrateMustHoldBeforeTheSizeMoves(t *testing.T) {
	sizes := newSizer(rate{kbps: 6000, fps: 60}, automatic)
	start := sizes.demand().area
	now := review(sizes, time.Now(), 1500*time.Millisecond, steady(2000))
	if sizes.demand().area != start {
		t.Fatal("a short dip changed the size")
	}
	now = review(sizes, now, time.Second, steady(6000))
	now = review(sizes, now, 1500*time.Millisecond, steady(2000))
	if sizes.demand().area != start {
		t.Fatal("two short dips were added together")
	}
	now = review(sizes, now, 2*time.Second, steady(2000))
	if sizes.demand().area >= start {
		t.Fatal("a lasting drop did not lower the size")
	}
	now = review(sizes, now, 4*time.Second, steady(6000))
	if sizes.demand().area == start {
		t.Fatal("the size came back too early")
	}
	review(sizes, now, 2*time.Second, steady(6000))
	if sizes.demand().area != start {
		t.Fatal("the size did not come back")
	}
}

func TestBitrateNoiseAroundAThresholdDoesNotFlap(t *testing.T) {
	sizes := newSizer(rate{kbps: 6000, fps: 60}, automatic)
	changes, previous, now := 0, sizes.demand().area, time.Now()
	for index := range 600 {
		now = review(sizes, now, sizeReviewInterval, steady([]int{3150, 3500, 3250, 3450}[index%4]))
		if current := sizes.demand().area; current != previous {
			changes, previous = changes+1, current
		}
	}
	if changes > 1 {
		t.Fatalf("the size changed %d times in five minutes", changes)
	}
}

type encoderModel struct {
	sizes *sizer
	now   time.Time
	cost  func(area int) time.Duration
}

func (m *encoderModel) run(length time.Duration) int {
	changes := 0
	for end := m.now.Add(length); m.now.Before(end); {
		area := m.sizes.demand().area
		took := m.cost(area)
		m.now = m.now.Add(max(took, frameInterval(60)))
		m.sizes.encoded(area, took, m.now)
		if m.sizes.demand().area != area {
			changes++
		}
	}
	return changes
}

func TestSlowEncoderGetsSmallerPicturesWithoutFlapping(t *testing.T) {
	model := &encoderModel{sizes: newSizer(rate{kbps: 20000, fps: 60}, automatic), now: time.Now()}
	model.cost = func(area int) time.Duration { return time.Duration(area) * 5 }
	model.run(3 * time.Second)
	if took := model.cost(model.sizes.demand().area); took > frameInterval(60)*overloadPercent/100 {
		t.Fatalf("encoding still takes %v", took)
	}
	if changes := model.run(10 * time.Minute); changes > 14 {
		t.Fatalf("the size changed %d times in ten minutes", changes)
	}
}

func TestSizeReturnsWhenTheEncoderRecovers(t *testing.T) {
	sizes := newSizer(rate{kbps: 20000, fps: 60}, automatic)
	full := sizes.demand().area
	model := &encoderModel{sizes: sizes, now: time.Now(), cost: func(int) time.Duration { return 25 * time.Millisecond }}
	model.run(5 * time.Second)
	if sizes.demand().area != ladder[len(ladder)-1].area {
		t.Fatal("a busy encoder kept large pictures")
	}
	model.cost = func(int) time.Duration { return 6 * time.Millisecond }
	model.run(time.Minute)
	if sizes.demand().area != full {
		t.Fatal("the size stayed low after the encoder recovered")
	}
}

func TestOccasionalPicturesDoNotCountAsOverload(t *testing.T) {
	sizes := newSizer(rate{kbps: 20000, fps: 60}, automatic)
	full, now := sizes.demand().area, time.Now()
	for range 200 {
		now = now.Add(500 * time.Millisecond)
		sizes.encoded(full, 30*time.Millisecond, now)
	}
	if sizes.demand().area != full {
		t.Fatal("rare slow pictures lowered the size")
	}
}

func TestAChosenSizeIsKeptUntilItIsAutomaticAgain(t *testing.T) {
	sizes := newSizer(rate{kbps: 20000, fps: 60}, automatic)
	before := sizeOf(sizes)
	sizes.setLimit(sizeLimit{size: media.Size{Width: 3840, Height: 2160}, keep: true})
	if got := sizeOf(sizes); got != retina {
		t.Fatalf("the full size gives %v, want %v", got, retina)
	}
	model := &encoderModel{sizes: sizes, now: time.Now(), cost: func(int) time.Duration { return 25 * time.Millisecond }}
	if changes := model.run(time.Minute); changes != 0 {
		t.Fatalf("a slow encoder changed a chosen size %d times", changes)
	}
	sizes.setLimit(sizeLimit{size: media.Size{Width: 1280, Height: 720}, keep: true})
	if got, want := sizeOf(sizes), (media.Size{Width: 1108, Height: 720}); got != want {
		t.Fatalf("720p gives %v, want %v", got, want)
	}
	sizes.setLimit(automatic)
	if got := sizeOf(sizes); got != before {
		t.Fatalf("automatic gives %v again, want %v", got, before)
	}
}
