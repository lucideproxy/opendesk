package surface

import (
	"errors"
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
)

var ErrUnreadable = errors.New("the picture could not be read back from the graphics adapter")

type Hardware interface {
	Device() any
	Lost() bool
	Read() (*nv12.Image, error)
}

type Surface struct {
	size     media.Size
	image    *nv12.Image
	hardware Hardware
	canvas   *canvasPool
	release  func()
}

func InMemory(image *nv12.Image, release func()) *Surface {
	return &Surface{size: image.Size, image: image, release: release}
}

func OnDevice(size media.Size, hardware Hardware, release func()) *Surface {
	return &Surface{size: size, hardware: hardware, release: release}
}

func Blank(size media.Size) *Surface { return InMemory(nv12.NewImage(size), func() {}) }

func (s *Surface) Size() media.Size { return s.size }

func (s *Surface) Release() { s.release() }

func (s *Surface) Hardware() Hardware { return s.hardware }

func (s *Surface) Device() any {
	if s.hardware == nil {
		return nil
	}
	return s.hardware.Device()
}

func (s *Surface) Lost() bool { return s.hardware != nil && s.hardware.Lost() }

func (s *Surface) Image() (*nv12.Image, error) {
	if s.image == nil {
		image, err := s.hardware.Read()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
		}
		s.image = image
	}
	return s.image, nil
}
