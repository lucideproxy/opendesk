//go:build windows

package windows

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel        = windows.NewLazySystemDLL("kernel32.dll")
	readCounter   = kernel.NewProc("QueryPerformanceCounter")
	readFrequency = kernel.NewProc("QueryPerformanceFrequency")
)

type counter struct{ perSecond int64 }

func newCounter() counter {
	var perSecond int64
	_, _, _ = readFrequency.Call(uintptr(unsafe.Pointer(&perSecond)))
	return counter{perSecond: max(perSecond, 1)}
}

func (c counter) now() int64 {
	var ticks int64
	_, _, _ = readCounter.Call(uintptr(unsafe.Pointer(&ticks)))
	return ticks
}

func (c counter) timeOf(ticks int64) time.Time {
	const oldest = 250 * time.Millisecond
	now := time.Now()
	age := time.Duration(float64(c.now()-ticks) / float64(c.perSecond) * float64(time.Second))
	if age < 0 || age > oldest {
		return now
	}
	return now.Add(-age)
}
