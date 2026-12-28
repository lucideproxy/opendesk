//go:build windows

package windows

const (
	wmNull               = 0x0000
	wmSize               = 0x0005
	wmActivate           = 0x0006
	wmSetFocus           = 0x0007
	wmKillFocus          = 0x0008
	wmEnable             = 0x000a
	wmSetText            = 0x000c
	wmPaint              = 0x000f
	wmClose              = 0x0010
	wmQueryEndSession    = 0x0011
	wmEraseBackground    = 0x0014
	wmSystemColorChange  = 0x0015
	wmEndSession         = 0x0016
	wmSettingChange      = 0x001a
	wmCancelMode         = 0x001f
	wmSetFont            = 0x0030
	wmContextMenu        = 0x007b
	wmDisplayChange      = 0x007e
	wmSetIcon            = 0x0080
	wmFrameActivate      = 0x0086
	wmDestroyed          = 0x0082
	wmKeyDown            = 0x0100
	wmCharacter          = 0x0102
	wmCommand            = 0x0111
	wmTimer              = 0x0113
	wmUpdateUIState      = 0x0128
	wmVerticalScroll     = 0x0115
	wmControlColorEdit   = 0x0133
	wmControlColorStatic = 0x0138
	wmMouseMove          = 0x0200
	wmLeftButtonDown     = 0x0201
	wmMouseWheel         = 0x020a
	wmMouseLeave         = 0x02a3
	wmDpiChanged         = 0x02e0
	wmGetScaledSize      = 0x02e4
	wmPrintClient        = 0x0318
	wmThemeChanged       = 0x031a
	wmUser               = 0x0400
	wmApp                = 0x8000
	buttonGetState       = 0x00f2
	buttonSetState       = 0x00f3
	buttonSetCheck       = 0x00f1
	editSetSelection     = 0x00b1
	editSetMargins       = 0x00d3
	buttonClicked        = 0
	editTakesFocus       = 0x0100
	editLosesFocus       = 0x0200
	editChanged          = 0x0300
	notifySelect         = wmUser
	notifyKeySelect      = wmUser + 1
	sizeMinimized        = 1
	buttonPushed         = 0x0004
	keyTab               = 0x09
	keyReturn            = 0x0d
	keyShift             = 0x10
	keyEscape            = 0x1b
	controlA             = 0x01
	controlBackspace     = 0x7f
	repeatedKey          = 1 << 30
)
