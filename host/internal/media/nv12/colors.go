package nv12

const (
	lumaBlue     = 16
	lumaRed      = 47
	lumaGreen    = 157
	lumaTopLane  = 48
	lumaShift    = 56
	lumaWeights  = lumaGreen<<16 | lumaRed<<32 | lumaBlue<<48
	lumaOffset   = 16<<weightBits + fullWeight/2
	chromaShift  = 19
	chromaOffset = 128<<chromaShift + 1<<(chromaShift-1)

	chromaMain  = 28784
	blueByGreen = 22189
	blueByRed   = 6595
	redByGreen  = 26145
	redByBlue   = 2639
)

func writeLuma(target []byte, row []uint64) {
	target = target[:len(row)]
	for index, pixel := range row {
		target[index] = byte((pixel*lumaWeights + lumaOffset<<lumaTopLane) >> lumaShift)
	}
}

func writeChroma(target []byte, top, bottom []uint64) {
	bottom = bottom[:len(top)]
	target = target[:len(top)]
	left := top[0] + bottom[0]
	for index := 1; index < len(top); index += subsampling {
		center := top[index-1] + bottom[index-1]
		right := top[index] + bottom[index]
		sum := left + center*subsampling + right
		left = right
		blue := int64(sum & laneMask)
		red := int64(sum >> redLane & laneMask)
		green := int64(sum >> greenLane)
		target[index-1] = byte((blue*chromaMain - green*blueByGreen - red*blueByRed + chromaOffset) >> chromaShift)
		target[index] = byte((red*chromaMain - green*redByGreen - blue*redByBlue + chromaOffset) >> chromaShift)
	}
}
