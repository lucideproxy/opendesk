//go:build darwin

package darwin

/*
#cgo CFLAGS: -mmacosx-version-min=13.0 -fobjc-arc -Wall
#cgo LDFLAGS: -framework Foundation -framework CoreFoundation -framework CoreGraphics
#cgo LDFLAGS: -framework CoreMedia -framework CoreAudio -framework ScreenCaptureKit
*/
import "C"
