package nv12

import (
	"runtime"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
)

const (
	mostBands     = 8
	smallestSlice = 64
)

type Converter struct {
	from, to media.Size
	columns  axis
	rows     axis
	bands    []*band
}

type band struct {
	begin, end  int
	blended     []uint64
	top, bottom []uint64
	sources     [][]uint32
}

func NewConverter(from, to media.Size) *Converter {
	converter := &Converter{from: from, to: to, columns: newAxis(from.Width, to.Width), rows: newAxis(from.Height, to.Height)}
	pairs := to.Height / subsampling
	count := max(1, min(runtime.GOMAXPROCS(0), mostBands, to.Height/smallestSlice))
	for index := range count {
		made := &band{
			begin:  pairs * index / count * subsampling,
			end:    pairs * (index + 1) / count * subsampling,
			top:    make([]uint64, to.Width),
			bottom: make([]uint64, to.Width),
		}
		if converter.rows.scaled {
			made.sources = make([][]uint32, converter.rows.taps)
		}
		if converter.columns.scaled {
			made.blended = make([]uint64, from.Width)
		}
		converter.bands = append(converter.bands, made)
	}
	return converter
}

func (c *Converter) Fits(from, to media.Size) bool {
	return c != nil && c.from == from && c.to == to
}

func (c *Converter) Convert(target *Image, source bgra.Bitmap) {
	var running sync.WaitGroup
	for _, part := range c.bands[1:] {
		running.Go(func() { c.convertBand(target, source, part) })
	}
	c.convertBand(target, source, c.bands[0])
	running.Wait()
}

func (c *Converter) convertBand(target *Image, source bgra.Bitmap, part *band) {
	for row := part.begin; row < part.end; row += subsampling {
		c.load(part.top, source, row, part)
		c.load(part.bottom, source, row+1, part)
		writeLuma(target.luma(row), part.top)
		writeLuma(target.luma(row+1), part.bottom)
		writeChroma(target.chroma(row/subsampling), part.top, part.bottom)
	}
}

func (c *Converter) load(target []uint64, source bgra.Bitmap, row int, part *band) {
	if !c.columns.scaled {
		c.loadRow(target, source, row, part)
		return
	}
	c.loadRow(part.blended, source, row, part)
	blendColumns(target, part.blended, c.columns)
}

func (c *Converter) loadRow(target []uint64, source bgra.Bitmap, row int, part *band) {
	if !c.rows.scaled {
		expand(target, source.Row(row))
		return
	}
	start, weights := c.rows.at(row)
	for tap := range part.sources {
		part.sources[tap] = source.Row(start + tap)
	}
	blendRows(target, part.sources, weights)
}
