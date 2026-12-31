//go:build windows

package windows

import (
	"errors"
	"fmt"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
)

var errConversion = errors.New("the video processor is broken")

func conversions(t *testing.T, device *graphics.Device, turns int) map[string]conversion {
	t.Helper()
	all := map[string]conversion{"in memory": newMemoryConversion(device, turns)}
	if device.CanProcessVideo() && !runsUnderWine() {
		all["on the adapter"] = &deviceConversion{device: device, turns: turns}
	}
	return all
}

func TestPicturesAreUprightInEverySize(t *testing.T) {
	device := openDevice(t)
	upright := scene(media.Size{Width: 640, Height: 360})
	for turns := range 4 {
		frame := bgra.New(bgra.Turned(upright.Size, -turns))
		upright.Turn(frame, -turns)
		desktop := desktopShowing(t, device, frame)
		for name, converting := range conversions(t, device, turns) {
			for _, size := range []media.Size{upright.Size, {Width: 320, Height: 180}} {
				t.Run(fmt.Sprintf("%s, %d turns, %d wide", name, turns, size.Width), func(t *testing.T) {
					taken, err := converting.take(desktop, size)
					if err != nil {
						t.Fatal(err)
					}
					defer taken.Release()
					assertShows(t, taken, upright)
				})
			}
			converting.close()
		}
	}
}

type brokenConversion struct{ tried, closed int }

func (b *brokenConversion) take(*graphics.Texture, media.Size) (*surface.Surface, error) {
	b.tried++
	return nil, errConversion
}

func (b *brokenConversion) close() { b.closed++ }

func TestABrokenVideoProcessorIsReplacedForGood(t *testing.T) {
	device := openDevice(t)
	upright := scene(media.Size{Width: 320, Height: 180})
	desktop := desktopShowing(t, device, upright)
	broken := &brokenConversion{}
	converting := &bestConversion{conversion: broken, device: device, inside: true}
	defer converting.close()
	for range 3 {
		taken, err := converting.take(desktop, upright.Size)
		if err != nil {
			t.Fatal(err)
		}
		assertShows(t, taken, upright)
		taken.Release()
	}
	if broken.tried != 1 || broken.closed != 1 {
		t.Fatalf("the video processor was tried %d times and closed %d times", broken.tried, broken.closed)
	}
}

func videoPool(t *testing.T) (*picturePool, *graphics.Scaler) {
	t.Helper()
	device := openVideoDevice(t)
	size := media.Size{Width: 320, Height: 180}
	return newPicturePool(device, size), mustScale(t, device, desktopShowing(t, device, scene(size)))
}

func mustScale(t *testing.T, device *graphics.Device, desktop *graphics.Texture) *graphics.Scaler {
	t.Helper()
	scaler, err := device.NewScaler(desktop, desktop.Size, 0)
	if errors.Is(err, graphics.ErrNotImplemented) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scaler.Close)
	return scaler
}

func TestVideoPicturesAreReusedOnlyWhenNobodyNeedsThem(t *testing.T) {
	pool, scaler := videoPool(t)
	defer pool.close()
	first, err := pool.take(scaler)
	if err != nil {
		t.Fatal(err)
	}
	second, err := pool.take(scaler)
	if err != nil {
		t.Fatal(err)
	}
	first.texture.Value(keep)
	pool.giveBack(first)
	pool.giveBack(second)
	if next, err := pool.take(scaler); err != nil || next != second {
		t.Fatalf("got another picture than the unused one: %v", err)
	}
	if third, err := pool.take(scaler); err != nil || third == first {
		t.Fatalf("got a picture that an encoder still reads: %v", err)
	}
	first.texture.Release()
	if again, err := pool.take(scaler); err != nil || again != first {
		t.Fatalf("the picture did not become free again: %v", err)
	}
	for range 3 {
		pool.giveBack(pool.made[pool.taken-1])
	}
}

func takeEvery(t *testing.T, pool *picturePool, scaler *graphics.Scaler) []*videoPicture {
	t.Helper()
	taken := make([]*videoPicture, mostPictures)
	for index := range taken {
		picture, err := pool.take(scaler)
		if err != nil {
			t.Fatal(err)
		}
		taken[index] = picture
	}
	return taken
}

func TestThereAreOnlyAFewVideoPictures(t *testing.T) {
	pool, scaler := videoPool(t)
	taken := takeEvery(t, pool, scaler)
	if _, err := pool.take(scaler); !errors.Is(err, errPicturesInUse) {
		t.Fatalf("got %v", err)
	}
	for _, picture := range taken {
		picture.texture.Value(keep)
		pool.giveBack(picture)
	}
	oldest, err := pool.take(scaler)
	if err != nil || oldest != taken[0] {
		t.Fatalf("the oldest picture is not the next one: %v", err)
	}
	for _, picture := range taken {
		picture.texture.Release()
	}
	pool.close()
	if len(pool.made) == 0 {
		t.Fatal("a picture in use was destroyed")
	}
	pool.giveBack(oldest)
	if len(pool.made) != 0 {
		t.Fatal("the pictures were not destroyed")
	}
}
