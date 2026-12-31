//go:build windows

package windows

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/encoding"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
)

func shaded(shade int) bgra.Bitmap {
	made := bgra.New(fullHD.Size)
	level := uint32(30 + 20*shade)
	for y := range made.Size.Height {
		for x := range made.Row(y) {
			made.Row(y)[x] = 0xff000000 | level<<16 | level<<8 | level
		}
	}
	return made
}

func eventually(t *testing.T, reached func() bool, missing string) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); !reached(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(missing)
		}
	}
}

type shadedScreen struct {
	device     *graphics.Device
	desktop    *graphics.Texture
	conversion *bestConversion
}

func newShadedScreen(t *testing.T, device *graphics.Device) *shadedScreen {
	t.Helper()
	desktop := desktopShowing(t, device, shaded(0))
	mustScale(t, device, desktop)
	return &shadedScreen{device: device, desktop: desktop, conversion: newConversion(device, 0)}
}

func (s *shadedScreen) take(t *testing.T, shade int) *surface.Surface {
	t.Helper()
	s.device.WriteArea(s.desktop, bgra.Area{Size: s.desktop.Size}, shaded(shade))
	taken, err := s.conversion.take(s.desktop, s.desktop.Size)
	if err != nil {
		t.Fatal(err)
	}
	return taken
}

func (s *shadedScreen) encodeOnDevice(t *testing.T, session encoding.Session, shade int) *videoPicture {
	t.Helper()
	taken := s.take(t, shade)
	defer taken.Release()
	held, onDevice := taken.Hardware().(*videoPicture)
	if !onDevice {
		t.Fatal("the picture went through memory")
	}
	mustEncode(t, session, taken)
	return held
}

func (s *shadedScreen) pool() *picturePool { return s.conversion.conversion.(*deviceConversion).pool }

func TestPicturesAreUsedAgainOnlyAfterTheEncoderReturnedThem(t *testing.T) {
	pool, scaler := videoPool(t)
	defer pool.close()
	taken := takeEvery(t, pool, scaler)
	for _, picture := range taken {
		picture.lent()
		pool.giveBack(picture)
	}
	encodedTwice := taken[3]
	encodedTwice.lent()
	for range 2 {
		if _, err := pool.take(scaler); !errors.Is(err, errPicturesInUse) {
			t.Fatalf("got a picture that the encoder still reads: %v", err)
		}
		encodedTwice.returned()
	}
	next, err := pool.take(scaler)
	if err != nil || next != encodedTwice {
		t.Fatalf("got another picture than the returned one: %v", err)
	}
	pool.giveBack(next)
}

func TestDriversMayRememberReturnedPictures(t *testing.T) {
	pool, scaler := videoPool(t)
	defer pool.close()
	taken := takeEvery(t, pool, scaler)
	for _, picture := range taken {
		picture.texture.Value(keep)
		defer picture.texture.Release()
		pool.giveBack(picture)
	}
	taken[0].lent()
	next, err := pool.take(scaler)
	if err != nil || next != taken[1] {
		t.Fatalf("got another picture than the oldest returned one: %v", err)
	}
	pool.giveBack(next)
}

func TestAnEncoderMayKeepEveryPicture(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		device := openVideoDevice(t)
		fake := newDeviceEncoder(t, asynchronous)
		fake.keepsSamples = true
		session := fake.mustOpen(t, vendorNone, device)
		screen := newShadedScreen(t, device)
		defer screen.conversion.close()
		kept := make([]*videoPicture, mostPictures)
		for shade := range kept {
			kept[shade] = screen.encodeOnDevice(t, session, shade)
		}

		spare := screen.take(t, mostPictures)
		if _, inMemory := spare.Hardware().(*memoryPicture); !inMemory {
			t.Fatal("a picture was overwritten while the encoder reads it")
		}
		if spare.Device() != device {
			t.Fatal("a single picture in memory restarts the encoder")
		}
		assertShows(t, spare, shaded(mostPictures))
		for shade, picture := range kept {
			assertShows(t, surface.OnDevice(fullHD.Size, picture, func() {}), shaded(shade))
		}

		fake.returnSamples(1)
		eventually(t, kept[0].unread, "the returned picture still counts as read")
		mustEncode(t, session, spare)
		spare.Release()
		if got := fake.inputs[mostPictures]; got.texture != nil || got.bytes != nv12.Length(fullHD.Size) {
			t.Fatalf("the encoder got %+v", got)
		}
		if next := screen.encodeOnDevice(t, session, 0); next != kept[0] {
			t.Fatal("the returned picture was not used again")
		}
	})
}

func TestPicturesOutliveTheirPoolUntilTheEncoderReturnsThem(t *testing.T) {
	device := openVideoDevice(t)
	fake := newDeviceEncoder(t, true)
	fake.keepsSamples = true
	session, err := fake.open(vendorNone, device, fullHD)
	if err != nil {
		t.Fatal(err)
	}
	const shade = 5
	screen := newShadedScreen(t, device)
	picture := screen.encodeOnDevice(t, session, shade)
	texture := picture.texture
	texture.Value(keep)
	defer texture.Release()
	screen.conversion.close()
	if len(picture.pool.made) != 0 {
		t.Fatal("the pool waits for the encoder")
	}
	reading := newPicturePool(device, fullHD.Size)
	defer reading.close()
	assertShows(t, surface.OnDevice(fullHD.Size, &videoPicture{pool: reading, texture: texture}, func() {}), shaded(shade))
	users := texture.Users()

	session.Close()
	if picture.unread() {
		t.Fatal("a closed encoder lost the picture that it still reads")
	}
	fake.returnSamples(1)
	eventually(t, picture.unread, "the returned picture still counts as read")
	eventually(t, func() bool {
		left := texture.Users()
		return left < users && left <= picture.users
	}, "the returned sample still holds the texture")
}

func (s *shadedScreen) closeKeepingEvery(
	t *testing.T, asynchronous bool, shadeOf func(index int) int,
) (*fakeEncoder, []*videoPicture) {
	t.Helper()
	fake := newDeviceEncoder(t, asynchronous)
	fake.keepsSamples = true
	session, err := fake.open(vendorNone, s.device, fullHD)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	kept := make([]*videoPicture, mostPictures)
	for index := range kept {
		kept[index] = s.encodeOnDevice(t, session, shadeOf(index))
	}
	return fake, kept
}

func assertStillRead(t *testing.T, kept []*videoPicture, shadeOf func(index int) int) {
	t.Helper()
	for index, picture := range kept {
		if picture.unread() {
			t.Fatalf("picture %d counts as returned while a closed encoder reads it", index)
		}
		assertShows(t, surface.OnDevice(fullHD.Size, picture, func() {}), shaded(shadeOf(index)))
	}
}

func TestReplacedEncodersMayKeepEveryPicture(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		screen := newShadedScreen(t, openVideoDevice(t))
		defer screen.conversion.close()
		rising := func(index int) int { return index }
		falling := func(index int) int { return mostPictures - 1 - index }

		first, before := screen.closeKeepingEvery(t, asynchronous, rising)
		pool := screen.pool()
		assertStillRead(t, before, rising)
		_, after := screen.closeKeepingEvery(t, asynchronous, falling)
		if screen.pool() != pool {
			t.Fatal("the pictures come from another pool")
		}
		assertStillRead(t, before, rising)
		assertStillRead(t, after, falling)

		spare := screen.take(t, mostPictures)
		if _, inMemory := spare.Hardware().(*memoryPicture); !inMemory {
			t.Fatal("closed encoders make the pool grow without end")
		}
		spare.Release()

		first.returnSamples(1)
		eventually(t, before[0].unread, "the returned picture still counts as read")
		fresh := screen.take(t, mostPictures)
		defer fresh.Release()
		if _, onDevice := fresh.Hardware().(*videoPicture); !onDevice {
			t.Fatal("pictures still go through memory after the encoder returned one")
		}
		assertShows(t, fresh, shaded(mostPictures))
		assertStillRead(t, before[1:], func(index int) int { return rising(index + 1) })
		assertStillRead(t, after, falling)
	})
}

func TestPicturesOfClosedEncodersAreUsedAgainAfterTheirReturn(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		screen := newShadedScreen(t, openVideoDevice(t))
		defer screen.conversion.close()
		fake, kept := screen.closeKeepingEvery(t, asynchronous, func(index int) int { return index })
		fake.returnSamples(len(kept))
		for _, picture := range kept {
			eventually(t, picture.unread, "a returned picture still counts as read")
		}
		next := newDeviceEncoder(t, asynchronous)
		session := next.mustOpen(t, vendorNone, screen.device)
		for index := range 2 * mostPictures {
			picture := screen.encodeOnDevice(t, session, index%mostPictures)
			if !slices.Contains(kept, picture) {
				t.Fatal("a returned picture was replaced")
			}
			eventually(t, picture.unread, "a returned picture still counts as read")
		}
	})
}

func TestRefusedPicturesComeBack(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		screen := newShadedScreen(t, openVideoDevice(t))
		defer screen.conversion.close()
		fake := newDeviceEncoder(t, asynchronous)
		fake.refusals = 3
		picture := screen.encodeOnDevice(t, fake.mustOpen(t, vendorNone, screen.device), 0)
		eventually(t, picture.unread, "a refused picture counts as read")
	})
}

func orphanEvery(t *testing.T, pool *picturePool, scaler *graphics.Scaler) []*videoPicture {
	t.Helper()
	taken := takeEvery(t, pool, scaler)
	for _, picture := range taken {
		picture.lent()
		pool.giveBack(picture)
		picture.orphan()
	}
	return taken
}

func TestOnlyAFewPicturesOfClosedEncodersAreReplaced(t *testing.T) {
	pool, scaler := videoPool(t)
	defer pool.close()
	first := orphanEvery(t, pool, scaler)
	second := orphanEvery(t, pool, scaler)
	for _, picture := range second {
		if slices.Contains(first, picture) {
			t.Fatal("got a picture that a closed encoder still reads")
		}
	}
	for range 2 {
		if _, err := pool.take(scaler); !errors.Is(err, errPicturesInUse) {
			t.Fatalf("got one picture too many: %v", err)
		}
	}

	first[2].returned()
	fresh, err := pool.take(scaler)
	if err != nil || slices.Contains(first, fresh) || slices.Contains(second, fresh) {
		t.Fatalf("got no new picture: %v", err)
	}
	second[5].returned()
	again, err := pool.take(scaler)
	if err != nil || again != second[5] {
		t.Fatalf("got another picture than the returned one: %v", err)
	}
	if len(pool.made) != mostPictures || len(pool.replaced) != mostReplaced {
		t.Fatalf("there are %d pictures and %d replaced ones", len(pool.made), len(pool.replaced))
	}
	pool.giveBack(fresh)
	pool.giveBack(again)
}

func TestRunningEncodersKeepTheirPicturesInThePool(t *testing.T) {
	pool, scaler := videoPool(t)
	defer pool.close()
	orphans := orphanEvery(t, pool, scaler)
	for _, picture := range orphans {
		picture.returned()
	}
	for _, picture := range takeEvery(t, pool, scaler) {
		picture.lent()
		pool.giveBack(picture)
	}
	if _, err := pool.take(scaler); !errors.Is(err, errPicturesInUse) {
		t.Fatalf("replaced a picture of a running encoder: %v", err)
	}
	if len(pool.replaced) != 0 {
		t.Fatalf("%d pictures were replaced", len(pool.replaced))
	}
}

func TestHardwareEncodersOfThisComputerReturnTheirPictures(t *testing.T) {
	if runsUnderWine() {
		t.Skip("Wine has encoders of its own")
	}
	leave, err := mediaFoundation{}.EnterThread()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(leave)
	device := openVideoDevice(t)
	codecs, err := mediaFoundation{}.Codecs(device)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range codecs {
		t.Run(candidate.Name(), func(t *testing.T) {
			defer candidate.Release()
			session, err := candidate.Open(fullHD)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if _, onDevice := session.(*deviceSession); !onDevice {
				t.Skip("this encoder reads pictures from memory")
			}
			screen := newShadedScreen(t, device)
			defer screen.conversion.close()
			for index := range 4 * mostPictures {
				screen.encodeOnDevice(t, session, index%mostPictures)
			}
			reportPictures(t, screen.pool())
			spare, err := screen.conversion.takeSpare(screen.desktop, fullHD.Size)
			if err != nil {
				t.Fatal(err)
			}
			defer spare.Release()
			if len(mustEncode(t, session, spare).Data) == 0 {
				t.Fatal("the encoder does not answer a picture in memory between pictures on the device")
			}
		})
	}
}

func reportPictures(t *testing.T, pool *picturePool) {
	t.Helper()
	read, remembered := 0, 0
	for _, picture := range pool.made {
		switch {
		case !picture.unread():
			read++
		case !picture.forgotten():
			remembered++
		}
	}
	t.Logf("%d pictures of %v: the encoder still reads %d and its driver remembers %d others",
		len(pool.made), pool.size, read, remembered)
}
