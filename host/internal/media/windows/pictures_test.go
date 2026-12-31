//go:build windows

package windows

import (
	"errors"
	"testing"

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
	if left := fake.kept[0].Users(); left != 1 {
		t.Fatalf("%d users of the sample are left, want only the encoder", left)
	}
	fake.returnSamples(1)
	if left := texture.Users(); left >= users || left > picture.users {
		t.Fatalf("%d users of the texture are left of %d", left, users)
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
