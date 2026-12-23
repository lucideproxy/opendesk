//go:build darwin

package darwin

import "github.com/lucideproxy/opendesk/host/internal/media"

const (
	largestArea         = 3840 * 2160
	encodedPixelsPerSec = largestArea * 30
	macroblockSide      = 16
	macroblocksPerSec   = 2_073_600
)

type rung struct {
	area    int
	minKbps int
}

var ladder = []rung{
	{area: largestArea, minKbps: 17000},
	{area: 3136 * 1764, minKbps: 14000},
	{area: largestArea / 2, minKbps: 8500},
	{area: 2304 * 1296, minKbps: 6500},
	{area: 1920 * 1080, minKbps: 3300},
	{area: 1632 * 918, minKbps: 0},
}

func rungForBitrate(kbps int) int {
	for index, candidate := range ladder {
		if kbps >= candidate.minKbps {
			return index
		}
	}
	return len(ladder) - 1
}

func rungForFrameRate(fps int) int {
	for index, candidate := range ladder {
		if candidate.area*fps <= encodedPixelsPerSec {
			return index
		}
	}
	return len(ladder) - 1
}

func rungBelow(area int) int {
	for index, candidate := range ladder {
		if candidate.area < area {
			return index
		}
	}
	return len(ladder) - 1
}

func allowedFrameRate(size media.Size, fps int) int {
	return min(fps, macroblocksPerSec/(macroblocks(size.Width)*macroblocks(size.Height)))
}

func macroblocks(length int) int { return (length + macroblockSide - 1) / macroblockSide }
