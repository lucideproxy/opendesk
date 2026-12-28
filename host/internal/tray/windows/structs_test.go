//go:build windows

package windows

import (
	"testing"
	"unsafe"
)

func TestStructsAreLaidOutLikeInWindows(t *testing.T) {
	var (
		class  windowClass
		notify notifyIcon
		opened launch
		next   message
		bar    scrollInfo
	)
	for name, sizes := range map[string][2]uintptr{
		"MSG":                         {unsafe.Sizeof(next), 48},
		"MSG.wParam":                  {unsafe.Offsetof(next.wParam), 16},
		"MSG.pt":                      {unsafe.Offsetof(next.at), 36},
		"WNDCLASSEXW":                 {unsafe.Sizeof(class), 80},
		"WNDCLASSEXW.hInstance":       {unsafe.Offsetof(class.instance), 24},
		"WNDCLASSEXW.lpszClassName":   {unsafe.Offsetof(class.className), 64},
		"PAINTSTRUCT":                 {unsafe.Sizeof(paintStruct{}), 72},
		"BITMAPINFOHEADER":            {unsafe.Sizeof(bitmapHeader{}), 40},
		"MONITORINFO":                 {unsafe.Sizeof(monitorInfo{}), 40},
		"SCROLLINFO":                  {unsafe.Sizeof(bar), 28},
		"SCROLLINFO.nTrackPos":        {unsafe.Offsetof(bar.tracking), 24},
		"TRACKMOUSEEVENT":             {unsafe.Sizeof(mouseTracking{}), 24},
		"HIGHCONTRASTW":               {unsafe.Sizeof(highContrast{}), 16},
		"WTA_OPTIONS":                 {unsafe.Sizeof(frameOptions{}), 8},
		"SHELLEXECUTEINFOW":           {unsafe.Sizeof(opened), 112},
		"SHELLEXECUTEINFOW.lpFile":    {unsafe.Offsetof(opened.file), 24},
		"SHELLEXECUTEINFOW.nShow":     {unsafe.Offsetof(opened.show), 48},
		"SHELLEXECUTEINFOW.dwHotKey":  {unsafe.Offsetof(opened.hotKey), 88},
		"NOTIFYICONDATAW":             {unsafe.Sizeof(notify), 976},
		"NOTIFYICONDATAW.hIcon":       {unsafe.Offsetof(notify.icon), 32},
		"NOTIFYICONDATAW.szTip":       {unsafe.Offsetof(notify.tip), 40},
		"NOTIFYICONDATAW.uVersion":    {unsafe.Offsetof(notify.version), 816},
		"NOTIFYICONDATAW.guidItem":    {unsafe.Offsetof(notify.identifier), 952},
		"NOTIFYICONDATAW.dwInfoFlags": {unsafe.Offsetof(notify.infoFlags), 948},
	} {
		if sizes[0] != sizes[1] {
			t.Errorf("%s is %d, want %d", name, sizes[0], sizes[1])
		}
	}
}
