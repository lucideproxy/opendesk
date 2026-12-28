package shapes

const (
	BytesPerPixel = 4
	MaxPixelSide  = 2 * maxPoints
)

type Bitmap struct {
	Data          []byte
	Width, Height int
}

func NewBitmap(width, height int) Bitmap {
	return Bitmap{Data: make([]byte, width*height*BytesPerPixel), Width: width, Height: height}
}

func (b *Bitmap) Resize(width, height int) {
	b.Data, b.Width, b.Height = b.Data[:width*height*BytesPerPixel], width, height
}
