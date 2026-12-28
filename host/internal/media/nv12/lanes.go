package nv12

const (
	blueAndRed = 0x00ff00ff
	green      = 0x0000ff00
	greenShift = 24
	redLane    = 16
	greenLane  = 32
	laneMask   = 0xffff

	laneRounding = 0x0000_0080_0080_0080
	laneBytes    = 0x0000_00ff_00ff_00ff
)

func lanes(pixel uint32) uint64 {
	return uint64(pixel&blueAndRed) | uint64(pixel&green)<<greenShift
}

func settle(sum uint64) uint64 { return (sum + laneRounding) >> weightBits & laneBytes }

func expand(target []uint64, pixels []uint32) {
	pixels = pixels[:len(target)]
	for index, pixel := range pixels {
		target[index] = lanes(pixel)
	}
}

func blendRows(target []uint64, rows [][]uint32, weights []uint64) {
	switch len(rows) {
	case 2:
		blendTwoRows(target, rows[0], rows[1], weights[0], weights[1])
	case 3:
		blendThreeRows(target, rows[0], rows[1], rows[2], weights[0], weights[1], weights[2])
	default:
		blendManyRows(target, rows, weights)
	}
}

func blendTwoRows(target []uint64, first, second []uint32, a, b uint64) {
	first, second = first[:len(target)], second[:len(target)]
	for index := range target {
		target[index] = settle(lanes(first[index])*a + lanes(second[index])*b)
	}
}

func blendThreeRows(target []uint64, first, second, third []uint32, a, b, c uint64) {
	first, second, third = first[:len(target)], second[:len(target)], third[:len(target)]
	for index := range target {
		target[index] = settle(lanes(first[index])*a + lanes(second[index])*b + lanes(third[index])*c)
	}
}

func blendManyRows(target []uint64, rows [][]uint32, weights []uint64) {
	clear(target)
	for tap, row := range rows {
		row = row[:len(target)]
		weight := weights[tap]
		for index, pixel := range row {
			target[index] += lanes(pixel) * weight
		}
	}
	for index, sum := range target {
		target[index] = settle(sum)
	}
}

func blendColumns(target, source []uint64, columns axis) {
	switch columns.taps {
	case 2:
		for index := range target {
			start, weights := columns.at(index)
			taps := source[start:][:2]
			target[index] = settle(taps[0]*weights[0] + taps[1]*weights[1])
		}
	case 3:
		for index := range target {
			start, weights := columns.at(index)
			taps := source[start:][:3]
			target[index] = settle(taps[0]*weights[0] + taps[1]*weights[1] + taps[2]*weights[2])
		}
	default:
		for index := range target {
			start, weights := columns.at(index)
			var sum uint64
			for tap, weight := range weights {
				sum += source[start+tap] * weight
			}
			target[index] = settle(sum)
		}
	}
}
