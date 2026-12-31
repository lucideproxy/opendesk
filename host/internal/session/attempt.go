package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const (
	maxCandidates     = 64
	maxRTCPPacketSize = 1500
)

var errAnswerSignature = errors.New("the answer is not signed by the viewer")

type sessionID struct {
	session string
	attempt int
}

type attempt struct {
	id              sessionID
	viewer          viewer
	viewerChallenge string
	hostChallenge   string
	config          Config
	log             *slog.Logger
	drawsCursor     bool

	peer      *peer
	sender    *webrtc.RTPSender
	control   *controlChannel
	pointer   *webrtc.DataChannel
	input     *remoteInput
	gamepad   *remoteGamepad
	monitor   *display.Visitor
	capture   *capture
	pipeline  *pipeline
	governor  *bitrateGovernor
	keyframes *keyframeRequests
	track     *videoTrack
	sound     *soundSender

	deadline    *time.Timer
	connected   bool
	answered    bool
	early       []webrtc.ICECandidateInit
	candidates  int
	inputDenied atomic.Bool
	gamepadRuns sync.Once

	ctx         context.Context
	cancel      context.CancelFunc
	tasks       sync.WaitGroup
	peripherals sync.WaitGroup
	previous    <-chan struct{}
	idle        chan struct{}
	finished    chan struct{}
}

func newAttempt(config Config, request protocol.SessionRequest, viewer viewer) (*attempt, error) {
	codec := request.Video.Codecs[0]
	created, err := newPeer(request, codec, config.Sound != nil, config.TuneNetwork)
	if err != nil {
		return nil, err
	}
	a := &attempt{
		id: sessionID{request.SessionID, request.Attempt}, viewer: viewer,
		viewerChallenge: request.Challenge, hostChallenge: trust.RandomChallenge(),
		config:      config,
		drawsCursor: request.Video.Cursor == protocol.CursorLocal,
		log:         config.Log.With("session", request.SessionID, "attempt", request.Attempt),
		peer:        created, track: newVideoTrack(), keyframes: newKeyframeRequests(),
		capture: newCapture(captureConfig(request.Video, codec)),
		idle:    make(chan struct{}), finished: make(chan struct{}),
	}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.input = newRemoteInput(a.reportInput)
	a.gamepad = newRemoteGamepad(config.OpenGamepad, a.tell, a.log)
	a.monitor = config.Monitor.NewVisitor(viewer.CanControl())
	a.governor = newBitrateGovernor(a.capture.setBitrate)
	a.pipeline = newPipeline(a.track, a.keyframes, a.governor.current, a.announceSize)
	created.estimator.OnTargetBitrateChange(func(int) {
		a.governor.setEstimate(created.estimator.GetTargetBitrate() / bitsPerKilobit)
	})
	if err := a.addMedia(); err != nil {
		a.cancel()
		return nil, errors.Join(err, created.Close())
	}
	return a, nil
}

func captureConfig(video protocol.VideoRequest, codec protocol.Codec) media.Config {
	profile := media.ProfileBaseline
	if codec == protocol.CodecH264High {
		profile = media.ProfileHigh
	}
	return media.Config{
		MaxSize: media.Size{Width: video.MaxWidth, Height: video.MaxHeight},
		FPS:     video.MaxFPS, BitrateKbps: initialKbps, Profile: profile,
	}
}

func (a *attempt) addMedia() error {
	transceiver, err := a.peer.AddTransceiverFromTrack(a.track, webrtc.RTPTransceiverInit{
		Direction: webrtc.RTPTransceiverDirectionSendonly,
	})
	if err != nil {
		return fmt.Errorf("add video: %w", err)
	}
	a.sender = transceiver.Sender()
	if a.config.Sound != nil {
		if a.sound, err = newSoundSender(a.config.Sound, a.reportSound, a.log); err != nil {
			return err
		}
		if err := a.sound.join(a.peer); err != nil {
			return err
		}
	}
	control, err := a.peer.CreateDataChannel("control", &webrtc.DataChannelInit{Ordered: new(true)})
	if err != nil {
		return fmt.Errorf("add control channel: %w", err)
	}
	a.control = newControlChannel(control)
	control.OnOpen(func() {
		if err := a.control.opened(); err != nil {
			a.log.Debug("control channel closed early", "error", err)
		}
	})
	control.OnMessage(a.receiveControl)
	pointer, err := a.peer.CreateDataChannel("pointer", &webrtc.DataChannelInit{
		Ordered: new(false), MaxRetransmits: new(uint16(0)),
	})
	if err != nil {
		return fmt.Errorf("add pointer channel: %w", err)
	}
	a.pointer = pointer
	pointer.OnMessage(a.receivePointer)
	return nil
}

func (a *attempt) offer() (protocol.SessionOffer, error) {
	offer, err := a.peer.CreateOffer(nil)
	if err != nil {
		return protocol.SessionOffer{}, fmt.Errorf("create offer: %w", err)
	}
	if err := a.peer.SetLocalDescription(offer); err != nil {
		return protocol.SessionOffer{}, fmt.Errorf("apply offer: %w", err)
	}
	authority := a.config.Authority
	return protocol.SessionOffer{
		SessionID: a.id.session, Attempt: a.id.attempt, SDP: offer.SDP, Challenge: a.hostChallenge,
		Signature: authority.describe(trust.Offer, a.id, a.viewerChallenge, offer.SDP).Sign(authority.Key),
	}, nil
}

func (a *attempt) verify(answer protocol.SessionAnswer) error {
	description := a.config.Authority.describe(trust.Answer, a.id, a.hostChallenge, answer.SDP)
	if !description.Verify(a.viewer.ViewerKey, answer.Signature) {
		return errAnswerSignature
	}
	return nil
}

func (a *attempt) accept(answer webrtc.SessionDescription) error {
	if a.sound != nil && !acceptsSound(answer) {
		if err := a.sound.sender.Stop(); err != nil {
			return fmt.Errorf("leave out the sound: %w", err)
		}
		a.sound = nil
	}
	if err := a.peer.SetRemoteDescription(answer); err != nil {
		return fmt.Errorf("apply answer: %w", err)
	}
	a.answered = true
	for _, candidate := range a.early {
		a.applyCandidate(candidate)
	}
	a.early = nil
	return nil
}

func (a *attempt) addCandidate(candidate *protocol.Candidate) {
	if candidate == nil || candidate.Candidate == "" {
		return
	}
	if a.candidates++; a.candidates > maxCandidates {
		return
	}
	converted := webrtc.ICECandidateInit{
		Candidate: candidate.Candidate, SDPMid: candidate.SDPMid,
		SDPMLineIndex: candidate.SDPMLineIndex, UsernameFragment: candidate.UsernameFragment,
	}
	if !a.answered {
		a.early = append(a.early, converted)
		return
	}
	a.applyCandidate(converted)
}

func (a *attempt) applyCandidate(candidate webrtc.ICECandidateInit) {
	if err := a.peer.AddICECandidate(candidate); err != nil {
		a.log.Debug("ignored a network candidate", "error", err)
	}
}

func (a *attempt) receiveControl(message webrtc.DataChannelMessage) {
	if !message.IsString {
		return
	}
	parsed, err := protocol.ParseControlFromViewer(message.Data)
	if err != nil {
		a.log.Debug("ignored a control message", "error", err)
		return
	}
	switch parsed := parsed.(type) {
	case protocol.Ping:
		a.tell(protocol.Pong(parsed))
	case protocol.Settings:
		a.applySettings(parsed)
	case protocol.Sound:
		a.sound.turn(parsed.On)
	case protocol.Viewport:
		a.monitor.Fit(display.Size(parsed))
	case protocol.Gamepad:
		if a.viewer.CanControl() {
			a.gamepad.request(parsed)
		}
	default:
		a.input.handleControl(parsed)
	}
}

func (a *attempt) applySettings(settings protocol.Settings) {
	a.governor.setLimit(settings.MaxKbps)
	a.capture.setFrameRate(settings.MaxFPS)
	if size := settings.Size; size != nil {
		a.capture.setMaxSize(media.Size{Width: size.MaxWidth, Height: size.MaxHeight}, size.Keep)
	}
}

func (a *attempt) receivePointer(message webrtc.DataChannelMessage) {
	if protocol.IsGamepadPacket(message.Data) {
		a.receiveGamepad(message)
		return
	}
	packet, err := protocol.DecodePointer(message.Data)
	if err != nil || message.IsString {
		return
	}
	a.input.handlePointer(packet)
}

func (a *attempt) receiveGamepad(message webrtc.DataChannelMessage) {
	packet, err := protocol.DecodeGamepad(message.Data)
	if err != nil || message.IsString || !a.viewer.CanControl() {
		return
	}
	a.gamepad.handle(packet)
}

func (a *attempt) tell(message protocol.Message) {
	if err := a.control.send(message); err != nil {
		a.log.Debug("could not send a control message", "type", message.Type(), "error", err)
	}
}

func (a *attempt) announceSize(size media.Size, first bool) {
	a.tell(protocol.Display{Width: size.Width, Height: size.Height})
	if !first {
		a.tell(protocol.Notice{Code: protocol.NoticeDisplayChanged})
	}
}

func (a *attempt) readFeedback() {
	buffer := make([]byte, maxRTCPPacketSize)
	for {
		length, _, err := a.sender.Read(buffer)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) || err != nil && a.ctx.Err() != nil {
			return
		}
		if err != nil {
			a.log.Debug("ignored video feedback", "error", err)
			continue
		}
		packets, err := rtcp.Unmarshal(buffer[:length])
		if err != nil {
			continue
		}
		for _, packet := range packets {
			switch packet.(type) {
			case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
				a.keyframes.ask()
			}
		}
	}
}

func (a *attempt) allowControl() {
	a.input.allow()
	a.gamepad.release()
	a.runGamepad()
}

func (a *attempt) withholdControl() {
	a.gamepad.withhold()
	a.runGamepad()
	a.stopInput()
}

func (a *attempt) runGamepad() {
	a.gamepadRuns.Do(func() { a.peripherals.Go(func() { a.gamepad.run(a.ctx) }) })
}

func (a *attempt) stopInput() {
	if err := a.input.stop(); err != nil {
		a.log.Warn("could not release all input", "error", err)
	}
}

func (a *attempt) close() {
	a.deadline.Stop()
	a.cancel()
	a.stopInput()
	a.gamepad.awaitUnplugged()
	go func() {
		defer close(a.finished)
		if err := a.capture.stop(); err != nil {
			a.log.Warn("could not stop the screen source", "error", err)
		}
		a.tasks.Wait()
		if a.previous != nil {
			<-a.previous
		}
		close(a.idle)
		if a.connected {
			a.control.drain()
		}
		if err := a.peer.Close(); err != nil {
			a.log.Debug("could not close the peer connection", "error", err)
		}
		a.peripherals.Wait()
	}()
}
