package windows

import (
	"slices"
	"strings"
)

const standardSide = 32

var enlargedStandardSides = []int{48, 64, 96, 128}

type standardCursor struct {
	setting string
	file    string
}

func (c standardCursor) looksDefault(baseSize uint64, path, windowsFolder string) bool {
	if baseSize != standardSide {
		return false
	}
	return path == "" || c.file != "" && strings.EqualFold(path, windowsFolder+`\Cursors\`+c.file)
}

func fittingScale(side int, displayScale float64, isStandard func() bool) float64 {
	if !slices.Contains(enlargedStandardSides, side) {
		return displayScale
	}
	if made := float64(side) / standardSide; made > displayScale && isStandard() {
		return made
	}
	return displayScale
}
