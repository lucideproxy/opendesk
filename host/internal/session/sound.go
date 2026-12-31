package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/audio"
)

const (
	soundPayloadType = 111
	soundRetry       = 2 * time.Second
	soundStream      = "opendesk-sound"
)

var soundCodec = webrtc.RTPCodecCapability{
	MimeType: webrtc.MimeTypeOpus, ClockRate: audio.SampleRate, Channels: audio.Channels,
	SDPFmtpLine: "minptime=10;useinbandfec=1;stereo=1;sprop-stereo=1",
}

type soundSender struct {
	source    audio.Source
	sender    *webrtc.RTPSender
	track     *webrtc.TrackLocalStaticRTP
	packer    *audio.Packer
	sequencer rtp.Sequencer
	base      uint32
	switched  chan bool
	report    func(error)
	log       *slog.Logger
}

func (m *Manager) ShareSound(source audio.Source) {
	m.post(func() {
		m.config.Sound = source
		for _, a := range m.attempts() {
			a.log.Info("the viewer has to reconnect because the sound setting changed")
			m.drop(a)
		}
	})
}

func registerSound(engine *webrtc.MediaEngine) error {
	parameters := webrtc.RTPCodecParameters{PayloadType: soundPayloadType, RTPCodecCapability: soundCodec}
	if err := engine.RegisterCodec(parameters, webrtc.RTPCodecTypeAudio); err != nil {
		return fmt.Errorf("register sound codec: %w", err)
	}
	return nil
}

func isSound(info *interceptor.StreamInfo) bool { return strings.HasPrefix(info.MimeType, "audio/") }

func newSoundSender(source audio.Source, report func(error), log *slog.Logger) (*soundSender, error) {
	track, err := webrtc.NewTrackLocalStaticRTP(soundCodec, "sound", soundStream)
	if err != nil {
		return nil, fmt.Errorf("create sound track: %w", err)
	}
	packer, err := audio.NewPacker()
	if err != nil {
		return nil, err
	}
	return &soundSender{
		source: source, track: track, packer: packer, sequencer: rtp.NewRandomSequencer(),
		base: randomTimestamp(), switched: make(chan bool, 1), report: report, log: log,
	}, nil
}

func (s *soundSender) join(peer *peer) error {
	transceiver, err := peer.AddTransceiverFromTrack(s.track, webrtc.RTPTransceiverInit{
		Direction: webrtc.RTPTransceiverDirectionSendonly,
	})
	if err != nil {
		return fmt.Errorf("add sound: %w", err)
	}
	s.sender = transceiver.Sender()
	return nil
}

func (s *soundSender) turn(on bool) {
	if s == nil {
		return
	}
	select {
	case <-s.switched:
	default:
	}
	s.switched <- on
}

func (s *soundSender) run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case on := <-s.switched:
			if on && !s.play(ctx) {
				return audio.ErrStopped
			}
		}
	}
}

func (s *soundSender) play(ctx context.Context) (mayPlayAgain bool) {
	s.log.Info("the viewer turned the sound on")
	playing, stop := context.WithCancel(ctx)
	ended := make(chan struct{})
	refused := false
	go func() {
		defer close(ended)
		refused = errors.Is(s.capture(playing), audio.ErrStopped)
	}()
	for on := true; on; {
		select {
		case <-ended:
			on = false
		case on = <-s.switched:
		}
	}
	stop()
	<-ended
	s.packer.Discard()
	s.report(nil)
	s.log.Info("the sound is off")
	return !refused
}

func (s *soundSender) capture(ctx context.Context) error {
	reported := ""
	for {
		working := time.AfterFunc(soundRetry, func() { s.report(nil) })
		err := s.source.Capture(ctx, func(block audio.Block) { s.deliver(ctx, block) })
		working.Stop()
		if ctx.Err() != nil && !errors.Is(err, audio.ErrStopped) {
			return nil
		}
		if err != nil && err.Error() != reported {
			reported = err.Error()
			s.log.Warn("the computer's sound is unavailable", "error", err)
		}
		if errors.Is(err, audio.ErrStopped) {
			return err
		}
		s.report(err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(soundRetry):
		}
	}
}

func (s *soundSender) deliver(ctx context.Context, block audio.Block) {
	if err := s.packer.Add(ctx, block, s.send); err != nil && ctx.Err() == nil {
		s.log.Debug("could not send sound", "error", err)
	}
}

func (s *soundSender) send(packet audio.Packet) error {
	return s.track.WriteRTP(&rtp.Packet{
		Header: rtp.Header{
			Version: 2, Marker: packet.Resumed, SequenceNumber: s.sequencer.NextSequenceNumber(),
			Timestamp: s.base + packet.Timestamp,
		},
		Payload: packet.Data,
	})
}

func (s *soundSender) discardFeedback() {
	buffer := make([]byte, maxRTCPPacketSize)
	for {
		if _, _, err := s.sender.Read(buffer); err != nil {
			return
		}
	}
}
