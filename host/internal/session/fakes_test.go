package session

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/media"
)

const waitLimit = 10 * time.Second

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func await[T any](t *testing.T, channel <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(waitLimit):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

type fakeInjector struct {
	lock   sync.Mutex
	events []string
	err    error
	closed bool
	typing *slowTyping
}

type slowTyping struct {
	started, interrupted, finished chan struct{}
	finish                         func()
}

func (f *fakeInjector) typeSlowly(t *testing.T) *slowTyping {
	t.Helper()
	typing := &slowTyping{started: make(chan struct{}), interrupted: make(chan struct{}), finished: make(chan struct{})}
	typing.finish = sync.OnceFunc(func() { close(typing.finished) })
	t.Cleanup(typing.finish)
	f.lock.Lock()
	defer f.lock.Unlock()
	f.typing = typing
	return typing
}

func (f *fakeInjector) slowTyping() *slowTyping {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.typing
}

func (f *fakeInjector) Interrupt() {
	if typing := f.slowTyping(); typing != nil {
		close(typing.interrupted)
	}
}

func (f *fakeInjector) record(format string, values ...any) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	if f.err != nil {
		return f.err
	}
	f.events = append(f.events, fmt.Sprintf(format, values...))
	return nil
}

func (f *fakeInjector) MoveTo(x, y float64) error { return f.record("move to %.3f %.3f", x, y) }
func (f *fakeInjector) MoveBy(dx, dy int) error   { return f.record("move by %d %d", dx, dy) }
func (f *fakeInjector) Wheel(dx, dy float64) error {
	return f.record("wheel %.1f %.1f", dx, dy)
}

func (f *fakeInjector) Button(button input.Button, down bool) error {
	return f.record("button %d %v", button, down)
}

func (f *fakeInjector) Key(code string, down bool) error { return f.record("key %s %v", code, down) }

func (f *fakeInjector) Text(text string) error {
	if typing := f.slowTyping(); typing != nil {
		close(typing.started)
		<-typing.finished
	}
	return f.record("text %s", text)
}

func (f *fakeInjector) Close() error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.closed = true
	return nil
}

func (f *fakeInjector) failWith(err error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.err = err
}

func (f *fakeInjector) recorded() []string {
	f.lock.Lock()
	defer f.lock.Unlock()
	return slices.Clone(f.events)
}

func (f *fakeInjector) isClosed() bool {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.closed
}

func (f *fakeInjector) saw(event string) bool { return slices.Contains(f.recorded(), event) }

type fakeSource struct {
	beforeClose func()

	startErr error
	hangs    bool
	failed   chan error
	wantKey  chan struct{}

	lock      sync.Mutex
	config    media.Config
	bitrates  []int
	rates     []int
	sizes     []media.Size
	keepsSize bool
	keyframes int
	started   bool
	closed    bool
	stop      context.CancelFunc
	streaming sync.WaitGroup
}

func newFakeSource() *fakeSource {
	return &fakeSource{failed: make(chan error, 1), wantKey: make(chan struct{}, 1)}
}

func annexB(keyframe bool, size int) []byte {
	body := make([]byte, size)
	for index := range body {
		body[index] = byte(index%250) + 3
	}
	if !keyframe {
		return append([]byte{0, 0, 0, 1, 0x41}, body...)
	}
	data := []byte{0, 0, 0, 1, 0x67, 0x64, 0, 0x1f, 0, 0, 0, 1, 0x68, 0xee, 0x3c, 0x80, 0, 0, 0, 1, 0x65}
	return append(data, body...)
}

func (f *fakeSource) Start(ctx context.Context, config media.Config, deliver func(media.Frame)) error {
	if f.startErr != nil {
		return f.startErr
	}
	ctx, stop := context.WithCancel(ctx)
	f.lock.Lock()
	f.config, f.started, f.stop = config, true, stop
	f.lock.Unlock()
	if f.hangs {
		<-ctx.Done()
		return ctx.Err()
	}
	f.streaming.Go(func() {
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for keyframe := true; ; {
			deliver(media.Frame{
				Data: annexB(keyframe, 3000), Keyframe: keyframe, Size: media.Size{Width: 1280, Height: 720},
				CapturedAt: time.Now(), EncodeTime: 2 * time.Millisecond,
			})
			keyframe = false
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			select {
			case <-f.wantKey:
				keyframe = true
			default:
			}
		}
	})
	return nil
}

func (f *fakeSource) RequestKeyframe() {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.keyframes++
	select {
	case f.wantKey <- struct{}{}:
	default:
	}
}

func (f *fakeSource) SetBitrate(kbps int) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.bitrates = append(f.bitrates, kbps)
}

func (f *fakeSource) SetFrameRate(fps int) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.rates = append(f.rates, fps)
}

func (f *fakeSource) SetMaxSize(size media.Size, keep bool) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.sizes, f.keepsSize = append(f.sizes, size), keep
}

func (f *fakeSource) Failed() <-chan error { return f.failed }

func (f *fakeSource) Close() error {
	if f.beforeClose != nil {
		f.beforeClose()
	}
	f.lock.Lock()
	f.closed = true
	stop := f.stop
	f.lock.Unlock()
	if stop != nil {
		stop()
	}
	f.streaming.Wait()
	return nil
}

func (f *fakeSource) stopLate() {
	f.lock.Lock()
	config := f.config
	f.lock.Unlock()
	config.ReportLateStop(fmt.Errorf("the abandoned capture ended: %w", media.ErrStoppedByUser))
}

func (f *fakeSource) inspect(read func(*fakeSource) bool) func() bool {
	return func() bool {
		f.lock.Lock()
		defer f.lock.Unlock()
		return read(f)
	}
}

func (f *fakeSource) isStarted() bool {
	return f.inspect(func(source *fakeSource) bool { return source.started })()
}

func (f *fakeSource) isClosed() bool {
	return f.inspect(func(source *fakeSource) bool { return source.closed })()
}
