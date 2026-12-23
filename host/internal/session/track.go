package session

import (
	"errors"
	"slices"
	"sync"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

const playoutDelayURI = "http://www.webrtc.org/experiments/rtp-hdrext/playout-delay"

var errNotBound = errors.New("the video track is not connected")

type trackBinding struct {
	writer         webrtc.TrackLocalWriter
	ssrc           uint32
	payloadType    uint8
	playoutDelayID uint8
}

type videoTrack struct {
	bound     chan struct{}
	bindOnce  sync.Once
	lock      sync.RWMutex
	binding   *trackBinding
	sequencer rtp.Sequencer
}

func newVideoTrack() *videoTrack {
	return &videoTrack{bound: make(chan struct{}), sequencer: rtp.NewRandomSequencer()}
}

func (t *videoTrack) ID() string { return "screen" }

func (t *videoTrack) StreamID() string { return "dididesk" }

func (t *videoTrack) RID() string { return "" }

func (t *videoTrack) Kind() webrtc.RTPCodecType { return webrtc.RTPCodecTypeVideo }

func (t *videoTrack) Bind(context webrtc.TrackLocalContext) (webrtc.RTPCodecParameters, error) {
	codecs := context.CodecParameters()
	index := slices.IndexFunc(codecs, func(codec webrtc.RTPCodecParameters) bool {
		return codec.MimeType == webrtc.MimeTypeH264
	})
	if index < 0 {
		return webrtc.RTPCodecParameters{}, webrtc.ErrUnsupportedCodec
	}
	binding := &trackBinding{
		writer: context.WriteStream(), ssrc: uint32(context.SSRC()), payloadType: uint8(codecs[index].PayloadType),
	}
	for _, extension := range context.HeaderExtensions() {
		if extension.URI == playoutDelayURI {
			binding.playoutDelayID = uint8(extension.ID)
		}
	}
	t.lock.Lock()
	t.binding = binding
	t.lock.Unlock()
	t.bindOnce.Do(func() { close(t.bound) })
	return codecs[index], nil
}

func (t *videoTrack) Unbind(webrtc.TrackLocalContext) error {
	t.lock.Lock()
	defer t.lock.Unlock()
	t.binding = nil
	return nil
}

func (t *videoTrack) write(payload []byte, timestamp uint32, last bool) error {
	t.lock.RLock()
	binding := t.binding
	t.lock.RUnlock()
	if binding == nil {
		return errNotBound
	}
	header := &rtp.Header{
		Version: 2, Marker: last, PayloadType: binding.payloadType, SSRC: binding.ssrc,
		SequenceNumber: t.sequencer.NextSequenceNumber(), Timestamp: timestamp,
	}
	if binding.playoutDelayID != 0 {
		delay, err := rtp.PlayoutDelayExtension{}.Marshal()
		if err != nil {
			return err
		}
		if err := header.SetExtension(binding.playoutDelayID, delay); err != nil {
			return err
		}
	}
	written, err := binding.writer.WriteRTP(header, payload)
	if err == nil && written == 0 {
		return errNotBound
	}
	return err
}
