package encoding

import (
	"sync/atomic"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

const smallestCeiling = 640 * 360

type Ceiling struct{ area atomic.Int64 }

func NewCeiling() *Ceiling {
	made := &Ceiling{}
	made.area.Store(pipeline.LargestArea)
	return made
}

func (c *Ceiling) Area() int { return int(c.area.Load()) }

func (c *Ceiling) refused(size media.Size) {
	c.area.Store(int64(max(size.Width*size.Height/2, smallestCeiling)))
}
