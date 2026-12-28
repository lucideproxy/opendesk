package shapes

import (
	"bytes"
	"testing"
)

func TestShrinkAveragesTheCoveredPixels(t *testing.T) {
	source := NewBitmap(4, 2)
	for index := range 4 * BytesPerPixel {
		source.Data[index] = 200
	}
	shrunk, err := Shrink(source, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := bytes.Repeat([]byte{100}, 8); !bytes.Equal(shrunk.Data, want) {
		t.Errorf("got %v", shrunk.Data)
	}
}
