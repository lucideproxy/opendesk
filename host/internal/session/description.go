package session

import (
	"slices"
	"strings"

	"github.com/pion/webrtc/v4"
)

func acceptsVideo(answer webrtc.SessionDescription) bool { return accepts(answer, "video", "H264/") }

func acceptsSound(answer webrtc.SessionDescription) bool { return accepts(answer, "audio", "OPUS/") }

func accepts(answer webrtc.SessionDescription, media, codec string) bool {
	parsed, err := answer.Unmarshal()
	if err != nil {
		return false
	}
	for _, section := range parsed.MediaDescriptions {
		if section.MediaName.Media != media || section.MediaName.Port.Value == 0 {
			continue
		}
		for _, attribute := range section.Attributes {
			isCodec := func(name string) bool { return strings.HasPrefix(strings.ToUpper(name), codec) }
			if attribute.Key == "rtpmap" && slices.ContainsFunc(strings.Fields(attribute.Value), isCodec) {
				return true
			}
		}
	}
	return false
}
