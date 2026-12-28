//go:build windows

package windows

import (
	"encoding/binary"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
)

const (
	metricScrollBarWidth = 2
	metricBigIcon        = 11
	metricMenusOpenLeft  = 40
	metricSmallIcon      = 49

	appIconResource = 1
	genericAppIcon  = 32512
	imageIcon       = 1
	iconVersion     = 0x00030000
	maskAlignment   = 32
	bytesPerPixel   = 4
)

func systemMetric(metric uintptr, scale layout.Scale) int {
	return int(int32(call(getSystemMetrics, metric, dpiOf(scale))))
}

func loadAppIcon(metric uintptr, scale layout.Scale) uintptr {
	size := uintptr(systemMetric(metric, scale))
	if icon := call(loadImage, thisModule(), appIconResource, imageIcon, size, size, 0); icon != 0 {
		return icon
	}
	return call(copyImage, call(loadIcon, 0, genericAppIcon), imageIcon, size, size, 0)
}

func makeIcon(size int, pixels []uint32) (uintptr, error) {
	header := bitmapHeader{
		size: uint32(unsafe.Sizeof(bitmapHeader{})), width: int32(size), height: int32(2 * size), planes: 1, bitsPerPixel: bitsPerPixel,
	}
	image := append([]byte(nil), unsafe.Slice((*byte)(unsafe.Pointer(&header)), unsafe.Sizeof(header))...)
	for start := len(pixels) - size; start >= 0; start -= size {
		for _, pixel := range pixels[start : start+size] {
			image = binary.LittleEndian.AppendUint32(image, pixel)
		}
	}
	image = append(image, make([]byte, (size+maskAlignment-1)/maskAlignment*bytesPerPixel*size)...)
	return attempt("make an icon", createIcon, uintptr(unsafe.Pointer(unsafe.SliceData(image))), uintptr(len(image)),
		1, iconVersion, uintptr(size), uintptr(size), 0)
}
