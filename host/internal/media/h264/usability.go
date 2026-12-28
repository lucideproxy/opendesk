package h264

const (
	unspecifiedVideoFormat = 5
	primariesBT709         = 1
	transferSRGB           = 13
	matrixBT709            = 1
	longestMotionVector    = 15
	noLimit                = 0
	noReordering           = 0
)

func writeUsability(writer *bitWriter, references uint32) {
	const (
		usabilityPresent     = true
		aspectRatioPresent   = false
		overscanPresent      = false
		chromaPlacePresent   = false
		timingPresent        = false
		networkBufferPresent = false
		videoBufferPresent   = false
		structurePresent     = false
	)
	writer.flag(usabilityPresent)
	writer.flag(aspectRatioPresent)
	writer.flag(overscanPresent)
	writeColors(writer)
	writer.flag(chromaPlacePresent)
	writer.flag(timingPresent)
	writer.flag(networkBufferPresent)
	writer.flag(videoBufferPresent)
	writer.flag(structurePresent)
	writeDecodingOrder(writer, references)
}

func writeColors(writer *bitWriter) {
	const (
		signalTypePresent  = true
		fullRange          = false
		descriptionPresent = true
	)
	writer.flag(signalTypePresent)
	writer.bits(unspecifiedVideoFormat, 3)
	writer.flag(fullRange)
	writer.flag(descriptionPresent)
	writer.bits(primariesBT709, 8)
	writer.bits(transferSRGB, 8)
	writer.bits(matrixBT709, 8)
}

func writeDecodingOrder(writer *bitWriter, references uint32) {
	const (
		restrictionPresent      = true
		vectorsLeaveThePicture  = true
		atLeastThePictureItself = 1
	)
	writer.flag(restrictionPresent)
	writer.flag(vectorsLeaveThePicture)
	writer.unsigned(noLimit)
	writer.unsigned(noLimit)
	writer.unsigned(longestMotionVector)
	writer.unsigned(longestMotionVector)
	writer.unsigned(noReordering)
	writer.unsigned(max(atLeastThePictureItself, references))
}
