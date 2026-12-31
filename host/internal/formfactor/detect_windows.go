package formfactor

import "github.com/lucideproxy/opendesk/host/internal/win32"

func Detect() FormFactor {
	raw, err := win32.SMBIOS()
	if err != nil {
		return Unknown
	}
	return FromSMBIOS(raw)
}
