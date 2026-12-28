package shapes

import (
	"bytes"
	"encoding/base64"
	"image/color"
	"image/png"
	"math/rand/v2"
	"testing"
)

func noisyLook(t *testing.T, points float64, pixels int) *Look {
	t.Helper()
	l := &Look{Width: points, Height: points / 2, Hotspot: Point{points / 2, points / 4}, Pixels: NewBitmap(pixels, pixels/2)}
	if _, err := rand.NewChaCha8([32]byte{}).Read(l.Pixels.Data); err != nil {
		t.Fatal(err)
	}
	for index := BytesPerPixel - 1; index < len(l.Pixels.Data); index += BytesPerPixel {
		l.Pixels.Data[index] = 255
	}
	return l
}

func TestAnOversizedCursorIsScaledUnderTheProtocolLimits(t *testing.T) {
	for _, test := range []struct {
		name          string
		points        float64
		pixels        int
		width, height float64
	}{
		{"too many bytes", 200, 400, 200, 100},
		{"too many points", 800, 1024, 512, 256},
	} {
		t.Run(test.name, func(t *testing.T) {
			shape, err := Encode(noisyLook(t, test.points, test.pixels), Shrink)
			if err != nil {
				t.Fatal(err)
			}
			if size := base64.StdEncoding.EncodedLen(len(shape.PNG)); size > 49152 || size < 49152/2 {
				t.Errorf("image is %d base64 characters", size)
			}
			if shape.Width != test.width || shape.Height != test.height ||
				shape.HotspotX != test.width/2 || shape.HotspotY != test.height/2 {
				t.Errorf("size %vx%v hotspot %v,%v", shape.Width, shape.Height, shape.HotspotX, shape.HotspotY)
			}
			config, err := png.DecodeConfig(bytes.NewReader(shape.PNG))
			if err != nil {
				t.Fatal(err)
			}
			if ratio := float64(config.Width) / float64(config.Height); ratio < 1.95 || ratio > 2.05 {
				t.Errorf("scaled to %dx%d", config.Width, config.Height)
			}
		})
	}
}

func TestTranslucentPixelsAndOrientationSurvive(t *testing.T) {
	l := &Look{Width: 20, Height: 20, Pixels: NewBitmap(40, 40)}
	copy(l.Pixels.Data, []byte{128, 0, 0, 128})
	shape, err := Encode(l, Shrink)
	if err != nil {
		t.Fatal(err)
	}
	picture, err := png.Decode(bytes.NewReader(shape.PNG))
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(picture.At(0, 0)); got != (color.NRGBA{255, 0, 0, 128}) {
		t.Errorf("top left pixel %+v", got)
	}
	if _, _, _, alpha := picture.At(39, 39).RGBA(); alpha != 0 {
		t.Errorf("bottom right alpha %d", alpha)
	}
}

func TestScalingKeepsTheTopAtTheTop(t *testing.T) {
	source := NewBitmap(40, 40)
	for index := range 40 * 20 * BytesPerPixel {
		source.Data[index] = 255
	}
	scaled, err := Shrink(source, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if top, bottom := scaled.Data[3], scaled.Data[len(scaled.Data)-1]; top < 250 || bottom > 5 {
		t.Errorf("alpha at the top %d, at the bottom %d", top, bottom)
	}
}

func TestOnlyRecentShapesAreRemembered(t *testing.T) {
	system := newFakeSystem()
	shapes := newReader(system.readLook, Shrink)
	first, err := shapes.current()
	if err != nil {
		t.Fatal(err)
	}
	for number := range rememberedShapes {
		system.lookNumber = byte(number + 2)
		if _, err := shapes.current(); err != nil {
			t.Fatal(err)
		}
	}
	system.lookNumber = 1
	again, err := shapes.current()
	if err != nil {
		t.Fatal(err)
	}
	if again == first {
		t.Error("the oldest shape was never dropped")
	}
	if len(shapes.remembered) != rememberedShapes || len(shapes.order) != rememberedShapes {
		t.Errorf("remembers %d shapes in %d places", len(shapes.remembered), len(shapes.order))
	}
}
