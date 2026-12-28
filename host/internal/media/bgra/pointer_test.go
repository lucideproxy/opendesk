package bgra

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

func packed(pixels ...uint32) []byte {
	var data []byte
	for _, pixel := range pixels {
		data = binary.LittleEndian.AppendUint32(data, pixel)
	}
	return data
}

func gray(size media.Size) Bitmap {
	made := New(size)
	for y := range size.Height {
		for x := range size.Width {
			made.Row(y)[x] = 0xff808080
		}
	}
	return made
}

func mustPointer(t *testing.T, layout PointerLayout, data []byte) *Pointer {
	t.Helper()
	made, err := NewPointer(layout, data)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func assertRow(t *testing.T, got Bitmap, y int, want ...uint32) {
	t.Helper()
	for x, pixel := range want {
		if got.Row(y)[x] != pixel {
			t.Fatalf("pixel %d,%d is %08x, want %08x", x, y, got.Row(y)[x], pixel)
		}
	}
}

func TestMonochromePointers(t *testing.T) {
	masks := []byte{0b00110000, 0, 0b01010000, 0}
	shape := mustPointer(t, PointerLayout{Kind: PointerMonochrome, Width: 4, Height: 2, Stride: 2}, masks)
	screen := gray(media.Size{Width: 4, Height: 1})
	shape.Draw(screen, 0, 0)
	assertRow(t, screen, 0, 0xff000000, 0xffffffff, 0xff808080, 0xff7f7f7f)
}

func TestColoredPointersAreBlended(t *testing.T) {
	pixels := packed(0xff102030, 0x00ffffff, 0x80ffffff, 0x80000000)
	shape := mustPointer(t, PointerLayout{Kind: PointerColor, Width: 4, Height: 1, Stride: 16}, pixels)
	screen := gray(media.Size{Width: 4, Height: 1})
	shape.Draw(screen, 0, 0)
	assertRow(t, screen, 0, 0xff102030, 0xff808080, 0xffc0c0c0, 0xff404040)
}

func TestMaskedPointersReplaceOrFlip(t *testing.T) {
	pixels := packed(0x00102030, 0xffffffff, 0xff000000, 0xff0000ff)
	shape := mustPointer(t, PointerLayout{Kind: PointerMasked, Width: 4, Height: 1, Stride: 16}, pixels)
	screen := gray(media.Size{Width: 4, Height: 1})
	shape.Draw(screen, 0, 0)
	assertRow(t, screen, 0, 0xff102030, 0xff7f7f7f, 0xff808080, 0xff80807f)
}

func TestPointersAreCutOffAtTheEdges(t *testing.T) {
	solid := make([]uint32, 9)
	for index := range solid {
		solid[index] = 0xff000000 | uint32(index)
	}
	shape := mustPointer(t, PointerLayout{Kind: PointerColor, Width: 3, Height: 3, Stride: 12}, packed(solid...))
	size := media.Size{Width: 4, Height: 4}
	for y := -4; y <= 5; y++ {
		for x := -4; x <= 5; x++ {
			screen := gray(size)
			shape.Draw(screen, x, y)
			for row := range size.Height {
				for column := range size.Width {
					want := uint32(0xff808080)
					if inX, inY := column-x, row-y; inX >= 0 && inX < 3 && inY >= 0 && inY < 3 {
						want = solid[inY*3+inX]
					}
					if got := screen.Row(row)[column]; got != want {
						t.Fatalf("pointer at %d,%d leaves %08x at %d,%d, want %08x", x, y, got, column, row, want)
					}
				}
			}
		}
	}
}

func TestMalformedPointersAreRefused(t *testing.T) {
	cases := map[string]struct {
		layout PointerLayout
		length int
	}{
		"unknown kind":     {PointerLayout{Kind: 3, Width: 1, Height: 1, Stride: 4}, 4},
		"no pixels":        {PointerLayout{Kind: PointerColor, Width: 0, Height: 0, Stride: 4}, 4},
		"only one mask":    {PointerLayout{Kind: PointerMonochrome, Width: 8, Height: 1, Stride: 1}, 1},
		"too little data":  {PointerLayout{Kind: PointerColor, Width: 2, Height: 2, Stride: 8}, 15},
		"crooked rows":     {PointerLayout{Kind: PointerColor, Width: 1, Height: 2, Stride: 6}, 64},
		"overlapping rows": {PointerLayout{Kind: PointerColor, Width: 4, Height: 2, Stride: 8}, 64},
		"absurdly large":   {PointerLayout{Kind: PointerColor, Width: 1 << 30, Height: 1 << 30, Stride: 1 << 32}, 64},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := NewPointer(test.layout, make([]byte, test.length)); !errors.Is(err, errPointerShape) {
				t.Fatalf("got %v", err)
			}
		})
	}
}
