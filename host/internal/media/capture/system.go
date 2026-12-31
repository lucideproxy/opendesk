package capture

import (
	"errors"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

var (
	ErrLocked  = errors.New("the screen is locked or asks for permission")
	ErrChanged = errors.New("the screen changed")
)

type Display struct {
	Name string
	X, Y int
	Size media.Size
}

type Update struct {
	At      time.Time
	Skipped bool
}

type Grabber interface {
	Size() media.Size
	Next(wait time.Duration) (shown Update, changed bool, err error)
	Picture(size media.Size) (*surface.Surface, error)
	Close()
}

type System interface {
	Enter() (leave func(), err error)
	Display() (Display, error)
	Duplicate(shown Display, hideCursor bool) (Grabber, error)
	Copy(shown Display, hideCursor bool) (Grabber, error)
}
