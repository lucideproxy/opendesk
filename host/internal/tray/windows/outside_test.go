//go:build windows

package windows

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	patience = 5 * time.Second

	buttonClick    = 0x00f5
	buttonGetCheck = 0x00f0
	keyUp          = 0x0101
	leftButtonUp   = 0x0202
	keySpace       = 0x20
	styleSlot      = ^uintptr(15)
	firstChild     = 5
	nextSibling    = 2
)

var (
	getWindow       = user32.NewProc("GetWindow")
	getWindowLong   = user32.NewProc("GetWindowLongPtrW")
	isWindowEnabled = user32.NewProc("IsWindowEnabled")
	getThreadState  = user32.NewProc("GetGUIThreadInfo")
)

type threadState struct {
	size, flags                               uint32
	active, focus, capture, menu, moved, held uintptr
	caret                                     windows.Rect
}

func eventually(t *testing.T, what string, happened func() bool) {
	t.Helper()
	for deadline := time.Now().Add(patience); !happened(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("this never happened: %s", what)
		}
	}
}

func windowTitled(title string) uintptr {
	return call(findWindow, uintptr(unsafe.Pointer(wide(windowClassName))), uintptr(unsafe.Pointer(wide(title))))
}

func childrenOf(window uintptr) (children []uintptr) {
	for child := call(getWindow, window, firstChild); child != 0; child = call(getWindow, child, nextSibling) {
		children = append(children, child)
	}
	return children
}

func classOf(window uintptr) string {
	name := make([]uint16, 64)
	if _, err := windows.GetClassName(windows.HWND(window), &name[0], int32(len(name))); err != nil {
		return err.Error()
	}
	return windows.UTF16ToString(name)
}

func describe(window uintptr) string {
	style, name := call(getWindowLong, window, styleSlot), strings.ReplaceAll(textOf(window), "&&", "&")
	kind := map[string]string{
		windowClassName: "window", "Static": "label", "Edit": "field", "Button": "button",
	}[classOf(window)]
	switch {
	case kind == "field" && style&fieldReadOnly != 0:
		kind = "code"
	case kind == "button" && style&0xf == buttonIsCheckBox && call(sendMessage, window, buttonGetCheck, 0, 0) != 0:
		kind, name = "switch", name+" on"
	case kind == "button" && style&0xf == buttonIsCheckBox:
		kind, name = "switch", name+" off"
	}
	if call(isWindowEnabled, window) == 0 {
		name += " (disabled)"
	}
	return kind + " " + name
}

func contentOf(window uintptr) (lines []string) {
	for _, child := range childrenOf(window) {
		lines = append(lines, describe(child))
	}
	return lines
}

func expectContent(t *testing.T, window uintptr, want ...string) {
	t.Helper()
	missing := want
	for deadline := time.Now().Add(patience); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		shown := contentOf(window)
		missing = slices.DeleteFunc(slices.Clone(want), func(line string) bool { return slices.Contains(shown, line) })
		if len(missing) == 0 {
			return
		}
	}
	t.Fatalf("%q lacks %q:\n%s", textOf(window), missing, strings.Join(contentOf(window), "\n"))
}

func controlIn(t *testing.T, window uintptr, description string) uintptr {
	t.Helper()
	expectContent(t, window, description)
	children := childrenOf(window)
	return children[slices.IndexFunc(children, func(child uintptr) bool { return describe(child) == description })]
}

func threadOf(t *testing.T, window uintptr) threadState {
	t.Helper()
	thread, err := windows.GetWindowThreadProcessId(windows.HWND(window), nil)
	if err != nil {
		t.Fatal(err)
	}
	state := threadState{size: uint32(unsafe.Sizeof(threadState{}))}
	if call(getThreadState, uintptr(thread), uintptr(unsafe.Pointer(&state))) == 0 {
		t.Fatal("the thread has no input state")
	}
	return state
}

func pressKey(window, key uintptr) {
	call(postMessage, window, wmKeyDown, key, 1)
	call(postMessage, window, keyUp, key, 1<<31|1<<30|1)
}

func typeText(window uintptr, text string) {
	for _, unit := range utf16.Encode([]rune(text)) {
		call(postMessage, window, wmCharacter, uintptr(unit), 1)
	}
}
