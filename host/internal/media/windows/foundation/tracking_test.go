//go:build windows

package foundation

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const keep = 1

func startedBuffer(t *testing.T) Buffer {
	t.Helper()
	stop, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	content, err := NewBuffer(16, 1)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func countNotices() (count int) {
	openNotices.Range(func(_, _ any) bool {
		count++
		return true
	})
	return count
}

func assertReturnedOnce(t *testing.T, returns *atomic.Int32) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); returns.Load() == 0 || countNotices() > 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the sample came back %d times and %d notices are left", returns.Load(), countNotices())
		}
	}
	if count := returns.Load(); count != 1 {
		t.Fatalf("the sample came back %d times", count)
	}
}

func TestTrackedSamplesComeBackAfterTheirLastUser(t *testing.T) {
	content := startedBuffer(t)
	var returns atomic.Int32
	sample, err := NewTrackedSample(content, func() { returns.Add(1) })
	content.Release()
	if err != nil {
		t.Fatal(err)
	}
	if err := sample.Schedule(time.Second, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	sample.Value(keep)
	sample.Release()
	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	if returns.Load() != 0 {
		t.Fatal("the sample came back while it is used")
	}
	if at, err := sample.Time(); err != nil || at != time.Second {
		t.Fatalf("the sample is due at %v: %v", at, err)
	}
	sample.Release()
	assertReturnedOnce(t, &returns)
}

func TestSamplesThatCannotBeTrackedComeBackAtOnce(t *testing.T) {
	content := startedBuffer(t)
	defer content.Release()
	available := createTrackedSample
	createTrackedSample = library.NewProc("MFCreateNothing")
	defer func() { createTrackedSample = available }()
	var returns atomic.Int32
	if _, err := NewTrackedSample(content, func() { returns.Add(1) }); err == nil {
		t.Fatal("got a sample from a missing function")
	}
	assertReturnedOnce(t, &returns)
}

func TestNoticesReportOnceHoweverTheyEnd(t *testing.T) {
	for name, invoked := range map[string]bool{"called": true, "only released": false} {
		t.Run(name, func(t *testing.T) {
			var returns atomic.Int32
			notice := newReturnNotice(func() { returns.Add(1) })
			notice.keep()
			if left := notice.release(); left != 1 || returns.Load() != 0 {
				t.Fatalf("%d users are left and the sample came back %d times", left, returns.Load())
			}
			if invoked {
				notice.invoke(nil)
			}
			notice.release()
			assertReturnedOnce(t, &returns)
		})
	}
}

func TestNoticesAreOnlyCallbacks(t *testing.T) {
	notice := newReturnNotice(func() {})
	for _, identifier := range []windows.GUID{interfaceUnknown, interfaceCallback} {
		var found *returnNotice
		if result := notice.find(&identifier, &found); result != succeeded || found != notice {
			t.Fatalf("%s is missing: %#x", identifier, result)
		}
		notice.release()
	}
	found := notice
	if result := notice.find(&interfaceSample, &found); result != noSuchInterface || found != nil {
		t.Fatalf("the callback claims to be a sample: %#x", result)
	}
	if left := notice.release(); left != 0 {
		t.Fatalf("%d users are left", left)
	}
}
