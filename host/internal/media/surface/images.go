package surface

import (
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
)

const mostSpareImages = 3

type Images struct {
	lock  sync.Mutex
	size  media.Size
	spare []*nv12.Image
}

func (i *Images) Take(size media.Size) *nv12.Image {
	i.lock.Lock()
	defer i.lock.Unlock()
	if size != i.size {
		i.size, i.spare = size, nil
	}
	if last := len(i.spare) - 1; last >= 0 {
		taken := i.spare[last]
		i.spare = i.spare[:last]
		return taken
	}
	return nv12.NewImage(size)
}

func (i *Images) Return(image *nv12.Image) {
	i.lock.Lock()
	defer i.lock.Unlock()
	if image.Size == i.size && len(i.spare) < mostSpareImages {
		i.spare = append(i.spare, image)
	}
}
