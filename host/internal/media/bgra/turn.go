package bgra

import (
	"runtime"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const (
	fullTurn  = 4
	tileSide  = 32
	mostBands = 8
)

type path struct{ origin, across, down int }

func Turned(size media.Size, quarterTurns int) media.Size {
	if quarterTurns%2 != 0 {
		return media.Size{Width: size.Height, Height: size.Width}
	}
	return size
}

func (b Bitmap) Turn(target Bitmap, quarterTurns int) {
	route := pathThrough(b.Size, target.Stride/PixelBytes, quarterTurns)
	tiles := (b.Size.Height + tileSide - 1) / tileSide
	bands := max(1, min(runtime.GOMAXPROCS(0), mostBands, tiles))
	var running sync.WaitGroup
	for band := range bands {
		begin, end := tiles*band/bands*tileSide, min(tiles*(band+1)/bands*tileSide, b.Size.Height)
		running.Go(func() { b.move(target.words(), route, begin, end) })
	}
	running.Wait()
}

func pathThrough(size media.Size, stride, quarterTurns int) path {
	right, bottom := size.Width-1, size.Height-1
	switch normalized(quarterTurns) {
	case 1:
		return path{origin: bottom, across: stride, down: -1}
	case 2:
		return path{origin: right + bottom*stride, across: -1, down: -stride}
	case 3:
		return path{origin: right * stride, across: -stride, down: 1}
	default:
		return path{across: 1, down: stride}
	}
}

func (b Bitmap) move(target []uint32, route path, begin, end int) {
	for top := begin; top < end; top += tileSide {
		for left := 0; left < b.Size.Width; left += tileSide {
			right := min(left+tileSide, b.Size.Width)
			for y := top; y < min(top+tileSide, end); y++ {
				index := route.origin + left*route.across + y*route.down
				for _, pixel := range b.Row(y)[left:right] {
					target[index] = pixel
					index += route.across
				}
			}
		}
	}
}

func normalized(quarterTurns int) int { return (quarterTurns%fullTurn + fullTurn) % fullTurn }
