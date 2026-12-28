//go:build windows

package gdi

import "golang.org/x/sys/windows"

var (
	drawing       = windows.NewLazySystemDLL("gdi32.dll")
	createContext = drawing.NewProc("CreateCompatibleDC")
	deleteContext = drawing.NewProc("DeleteDC")
	createSection = drawing.NewProc("CreateDIBSection")
	selectObject  = drawing.NewProc("SelectObject")
	deleteObject  = drawing.NewProc("DeleteObject")
	copyBits      = drawing.NewProc("BitBlt")
	finishDrawing = drawing.NewProc("GdiFlush")
	user          = windows.NewLazySystemDLL("user32.dll")
	openScreen    = user.NewProc("GetDC")
	closeScreen   = user.NewProc("ReleaseDC")
	findPointer   = user.NewProc("GetCursorInfo")
	describeShape = user.NewProc("GetIconInfo")
	drawShape     = user.NewProc("DrawIconEx")
	wholeScreen   = uintptr(0)
)
