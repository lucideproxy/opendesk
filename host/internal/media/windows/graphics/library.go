//go:build windows

package graphics

import (
	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

var (
	createDevice  = windows.NewLazySystemDLL("d3d11.dll").NewProc("D3D11CreateDevice")
	createFactory = windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
)

var (
	interfaceFactory       = win32.Identifier("770aae78-f26f-4dba-a829-253c83d1b387")
	interfaceOutput        = win32.Identifier("00cddea8-939b-4b83-a340-a685226666cc")
	interfaceTexture       = win32.Identifier("6f15aaf2-d208-4e89-9ab4-489535d34f9c")
	interfaceSharing       = win32.Identifier("9b7e4e00-342c-4106-a19f-4f2704f689f0")
	interfaceVideoDevice   = win32.Identifier("10ec4d5b-975a-4689-b9e4-d0aac30fe333")
	interfaceVideoContext  = win32.Identifier("61f21c45-3c0e-4a74-9cea-67100d9ad5e4")
	interfaceVideoContext1 = win32.Identifier("a7f026da-a5f8-4487-a564-15e34357651e")
)

const (
	ErrAccessDenied        win32.Result = 0x80070005
	ErrInvalidArgument     win32.Result = 0x80070057
	ErrNotImplemented      win32.Result = 0x80004001
	ErrNotFound            win32.Result = 0x887a0002
	ErrUnsupported         win32.Result = 0x887a0004
	ErrDeviceRemoved       win32.Result = 0x887a0005
	ErrDeviceHung          win32.Result = 0x887a0006
	ErrDeviceReset         win32.Result = 0x887a0007
	ErrNotAvailable        win32.Result = 0x887a0022
	ErrAccessLost          win32.Result = 0x887a0026
	ErrTimeout             win32.Result = 0x887a0027
	ErrSessionDisconnected win32.Result = 0x887a0028
)
