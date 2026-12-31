package formfactor

import (
	"strconv"
	"strings"
)

const (
	chassisDesktop     = 0x03
	chassisLowProfile  = 0x04
	chassisMiniTower   = 0x06
	chassisTower       = 0x07
	chassisPortable    = 0x08
	chassisLaptop      = 0x09
	chassisNotebook    = 0x0A
	chassisAllInOne    = 0x0D
	chassisSubNotebook = 0x0E
	chassisSpaceSaving = 0x0F
	chassisConvertible = 0x1F
	chassisMiniPC      = 0x23

	chassisTypeMask = 0x7F
)

func FromChassisType(value byte) FormFactor {
	switch value & chassisTypeMask {
	case chassisPortable, chassisLaptop, chassisNotebook, chassisSubNotebook, chassisConvertible:
		return Laptop
	case chassisDesktop, chassisLowProfile, chassisMiniTower, chassisTower, chassisSpaceSaving:
		return Desktop
	case chassisAllInOne:
		return AllInOne
	case chassisMiniPC:
		return Mini
	default:
		return Unknown
	}
}

func FromDMI(content string) FormFactor {
	value, err := strconv.ParseUint(strings.TrimSpace(content), 10, 8)
	if err != nil {
		return Unknown
	}
	return FromChassisType(byte(value))
}

func FromDeviceTree(content string) FormFactor {
	switch strings.TrimRight(content, "\x00\n") {
	case "laptop", "convertible":
		return Laptop
	case "desktop":
		return Desktop
	case "all-in-one":
		return AllInOne
	default:
		return Unknown
	}
}
