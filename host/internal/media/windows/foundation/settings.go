//go:build windows

package foundation

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	RateControlConstant  = 0
	ScenarioRemoteScreen = 1
	ScenarioCameraRecord = 5
)

var (
	SettingRateControl    = win32.Identifier("1c0608e9-370c-4710-8a58-cb6181c42423")
	SettingMeanBitrate    = win32.Identifier("f7222374-2144-4815-b550-a37f8e12ee52")
	SettingBufferSize     = win32.Identifier("0db96574-b6a4-4c8b-8106-3773de0310cd")
	SettingGroupLength    = win32.Identifier("95f31b26-95a4-41aa-9303-246a7fc6eef1")
	SettingBidirectional  = win32.Identifier("8d390aac-dc5c-4200-b57f-814d04babab2")
	SettingLowLatency     = win32.Identifier("9c27891a-ed7a-40e1-88e8-b22727a024ee")
	SettingArithmeticCode = win32.Identifier("ee6cad62-d305-4248-a50e-e1b255f7caf8")
	SettingForceKeyframe  = win32.Identifier("398c1b98-8353-475a-9ef2-8f265d260345")
	SettingTemporalLayers = win32.Identifier("19caebff-b74d-4cfd-8c27-c2f9d97d5f52")
	SettingScenario       = win32.Identifier("b28a6e64-3ff9-446a-8a4b-0d7a53413236")
)

const (
	methodIsModifiable = 4
	methodSetValue     = 9

	variantNumber  = 19
	variantBoolean = 11
	variantTrue    = 0xffff
)

type variant struct {
	kind     uint16
	reserved [3]uint16
	value    uint64
	second   uint64
}

type Codec struct{ *win32.Object }

func (c Codec) CanChange(setting *windows.GUID) bool {
	const yes = 0
	return c.Value(methodIsModifiable, uintptr(unsafe.Pointer(setting))) == yes
}

func (c Codec) SetNumber(setting *windows.GUID, value uint32) error {
	return c.set(setting, variant{kind: variantNumber, value: uint64(value)})
}

func (c Codec) Enable(setting *windows.GUID) error {
	return c.set(setting, variant{kind: variantBoolean, value: variantTrue})
}

func (c Codec) set(setting *windows.GUID, value variant) error {
	return c.Call(methodSetValue, uintptr(unsafe.Pointer(setting)), uintptr(unsafe.Pointer(&value)))
}
