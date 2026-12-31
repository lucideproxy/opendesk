package formfactor

import "golang.org/x/sys/unix"

func Detect() FormFactor {
	identifier, err := unix.Sysctl("hw.model")
	if err != nil {
		return Unknown
	}
	return FromMacModel(identifier)
}
