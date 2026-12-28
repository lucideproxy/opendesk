package raster

type Color uint32

const opaque = 0xff000000

func (c Color) Over(under Color, share float64) Color {
	mix := func(shift uint) Color {
		top, bottom := float64(c>>shift&0xff), float64(under>>shift&0xff)
		return Color(bottom+(top-bottom)*share+0.5) << shift
	}
	return mix(16) | mix(8) | mix(0)
}
