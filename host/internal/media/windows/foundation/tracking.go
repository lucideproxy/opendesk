//go:build windows

package foundation

import (
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodSetAllocator = 3

	succeeded       = 0
	noSuchInterface = 0x80004002
)

type returnNotice struct {
	methods    *[5]uintptr
	references atomic.Int32
	returned   func()
}

var (
	openNotices   sync.Map
	noticeMethods = sync.OnceValue(func() *[5]uintptr {
		return &[5]uintptr{
			windows.NewCallback((*returnNotice).find),
			windows.NewCallback((*returnNotice).keep),
			windows.NewCallback((*returnNotice).release),
			windows.NewCallback((*returnNotice).describe),
			windows.NewCallback((*returnNotice).invoke),
		}
	})
)

func newReturnNotice(returned func()) *returnNotice {
	made := &returnNotice{methods: noticeMethods(), returned: sync.OnceFunc(returned)}
	made.references.Store(1)
	openNotices.Store(made, nil)
	return made
}

func (n *returnNotice) find(identifier *windows.GUID, found **returnNotice) uintptr {
	if *identifier != interfaceUnknown && *identifier != interfaceCallback {
		*found = nil
		return noSuchInterface
	}
	n.keep()
	*found = n
	return succeeded
}

func (n *returnNotice) keep() uintptr { return uintptr(n.references.Add(1)) }

func (n *returnNotice) release() uintptr {
	left := n.references.Add(-1)
	if left == 0 {
		n.returned()
		openNotices.Delete(n)
	}
	return uintptr(left)
}

func (n *returnNotice) describe(_, _ *uint32) uintptr { return uintptr(errNotImplemented) }

func (n *returnNotice) invoke(_ *win32.Object) uintptr {
	n.returned()
	return succeeded
}

func NewTrackedSample(content Buffer, returned func()) (Sample, error) {
	notice := newReturnNotice(returned)
	defer notice.release()
	tracker, err := create(createTrackedSample, "tracked sample")
	if err != nil {
		return Sample{}, err
	}
	defer tracker.Release()
	found, err := tracker.As(&interfaceSample)
	if err != nil {
		return Sample{}, err
	}
	sample := Sample{Attributes{found}}
	if err := sample.fill(content); err != nil {
		sample.Release()
		return Sample{}, err
	}
	if err := tracker.Call(methodSetAllocator, uintptr(unsafe.Pointer(notice)), 0); err != nil {
		sample.Release()
		return Sample{}, fmt.Errorf("track a sample: %w", err)
	}
	return sample, nil
}
