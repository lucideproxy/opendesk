package mediatest

import "encoding/hex"

const (
	sequenceUnit = "000000016764002aacd940780227e584000003000400000301e23c60c658"
	pictureUnit  = "0000000168ebe3cb22c0"
	keyframeUnit = "00000001658884000a"
	deltaUnit    = "00000001419a246c"
)

func FullHDHeader() []byte { return unhex(sequenceUnit + pictureUnit) }

func BareKeyframe() []byte { return unhex(keyframeUnit) }

func FullHDKeyframe() []byte { return append(FullHDHeader(), BareKeyframe()...) }

func DeltaPicture() []byte { return unhex(deltaUnit) }

func unhex(text string) []byte {
	data, err := hex.DecodeString(text)
	if err != nil {
		panic(err)
	}
	return data
}
