package pipeline

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

var (
	hd           = media.Config{MaxSize: media.Size{Width: 1280, Height: 720}, FPS: 60, BitrateKbps: 6000}
	errTemporary = errors.New("temporary trouble")
)

type fakeSurface struct {
	size     media.Size
	releases atomic.Int32
}

func (f *fakeSurface) Size() media.Size { return f.size }

func (f *fakeSurface) Release() { f.releases.Add(1) }

func (f *fakeSurface) Paint(draw func(pixels []byte, stride int)) error {
	const bytesPerPixel = 4
	draw(make([]byte, bytesPerPixel*area(f.size)), bytesPerPixel*f.size.Width)
	return nil
}

type fakePool struct {
	size  media.Size
	taken *[]*fakeSurface
}

func (f fakePool) Take() (*fakeSurface, error) {
	taken := &fakeSurface{size: f.size}
	*f.taken = append(*f.taken, taken)
	return taken, nil
}

func (f fakePool) Release() {}

func newPattern(newEncoder EncoderFactory[*fakeSurface]) (media.Source, *[]*fakeSurface) {
	taken := &[]*fakeSurface{}
	return NewSource(OpenPattern(func(size media.Size) (CanvasPool[*fakeSurface], error) {
		return fakePool{size: size, taken: taken}, nil
	}), newEncoder), taken
}

type fakeScreen struct {
	waiting Mailbox[*fakeSurface]
	ended   chan error

	mutex   sync.Mutex
	demands []Demand
	shown   []*fakeSurface
	closed  int
	last    error
}

func newFakeScreen() *fakeScreen {
	return &fakeScreen{waiting: NewMailbox[*fakeSurface](), ended: make(chan error, 1)}
}

func (f *fakeScreen) open(_ context.Context, _ media.Config, wanted Demand) (Feed[*fakeSurface], error) {
	f.Adjust(wanted)
	return f, nil
}

func (f *fakeScreen) Size() media.Size {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	latest := f.demands[len(f.demands)-1]
	return Fit(retina, latest.Limit, latest.Area)
}

func (f *fakeScreen) Pictures() <-chan Picture[*fakeSurface] { return f.waiting }

func (f *fakeScreen) Failed() <-chan error { return f.ended }

func (f *fakeScreen) Adjust(wanted Demand) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.demands = append(f.demands, wanted)
}

func (f *fakeScreen) Close() {
	f.waiting.Discard()
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.closed++
	if f.last != nil {
		f.ended <- f.last
	}
}

func (f *fakeScreen) show() {
	shown := &fakeSurface{size: f.Size()}
	f.mutex.Lock()
	f.shown = append(f.shown, shown)
	f.mutex.Unlock()
	f.waiting.Put(Picture[*fakeSurface]{Surface: shown, CapturedAt: time.Now()})
}

func (f *fakeScreen) pictures() []*fakeSurface {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return slices.Clone(f.shown)
}

type fakeEncoder struct{}

func (fakeEncoder) Encode(_ *fakeSurface, forced bool) (AccessUnit, error) {
	return AccessUnit{Data: []byte{1}, Keyframe: forced}, nil
}

func (fakeEncoder) SetRate(int, int) error { return nil }

func (fakeEncoder) Close() {}

func workingEncoder(EncoderSettings) (Encoder[*fakeSurface], error) { return fakeEncoder{}, nil }

func startStillScreen(
	t *testing.T, factory EncoderFactory[*fakeSurface],
) (*fakeScreen, media.Source, *mediatest.Recorder) {
	t.Helper()
	screen := newFakeScreen()
	started := NewSource(screen.open, factory)
	recorded := mediatest.Start(t, started, hd)
	screen.show()
	synctest.Wait()
	return screen, started, recorded
}

func assertReleasedOnce(t *testing.T, surfaces []*fakeSurface) {
	t.Helper()
	for index, surface := range surfaces {
		if releases := surface.releases.Load(); releases != 1 {
			t.Fatalf("picture %d of %d was released %d times", index, len(surfaces), releases)
		}
	}
}
