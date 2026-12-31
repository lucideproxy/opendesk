package session

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/gcc"
	"github.com/pion/opus"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/audio/tone"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const soundTicksPerPacket = 960

type fakeSound struct {
	lock    sync.Mutex
	err     error
	starts  int
	running int
	unplug  context.CancelCauseFunc
}

func (f *fakeSound) Capture(ctx context.Context, deliver func(audio.Block)) error {
	if err := f.start(); err != nil {
		return err
	}
	defer f.finish()
	plugged, unplug := context.WithCancelCause(ctx)
	defer unplug(nil)
	f.lock.Lock()
	f.unplug = unplug
	f.lock.Unlock()
	if err := (tone.Source{}).Capture(plugged, deliver); err != nil || ctx.Err() != nil {
		return err
	}
	return context.Cause(plugged)
}

func (f *fakeSound) disconnect(err error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.unplug(err)
}

func (f *fakeSound) start() error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.starts++
	if f.err == nil {
		f.running++
	}
	return f.err
}

func (f *fakeSound) finish() {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.running--
}

func (f *fakeSound) failWith(err error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.err = err
}

func (f *fakeSound) counts() (starts, running int) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.starts, f.running
}

func (f *fakeSound) expect(t *testing.T, starts, running int) {
	t.Helper()
	eventually(t, "the sound capture to settle", func() bool {
		started, active := f.counts()
		return started == starts && active == running
	})
}

func startAudibleHost(t *testing.T) (*testHost, *fakeSound) {
	t.Helper()
	sound := &fakeSound{}
	h := startHostSharing(t, protocol.IssuerDevice, sound)
	return h, sound
}

func (v *testViewer) turnSound(on bool) {
	v.t.Helper()
	v.sendControl(protocol.Sound{On: on})
}

func (v *testViewer) awaitSound() *rtp.Packet {
	v.t.Helper()
	return await(v.t, v.sound, "sound")
}

func (v *testViewer) expectSilence() {
	v.t.Helper()
	select {
	case <-v.sound:
		v.t.Fatal("sound arrived without being asked for")
	case <-time.After(150 * time.Millisecond):
	}
}

func TestAHostThatDoesNotShareSoundOffersNone(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.request()
	offer := v.offered()
	if strings.Contains(offer.SDP, "m=audio") || strings.Contains(strings.ToLower(offer.SDP), "opus") {
		t.Fatalf("the offer has sound:\n%s", offer.SDP)
	}
	v.answer(offer)
	v.awaitOpen()
	v.turnSound(true)
	v.awaitVideo()
	v.expectSilence()
	v.expectAlive()
}

func TestSoundFlowsOnlyWhileTheViewerWantsIt(t *testing.T) {
	h, sound := startAudibleHost(t)
	v := h.newViewer(t, "user-1")
	v.request()
	offer := v.offered()
	video, audible := strings.Index(offer.SDP, "m=video"), strings.Index(offer.SDP, "m=audio")
	if video < 0 || audible < video || !strings.Contains(offer.SDP[audible:], "a=sendonly") {
		t.Fatalf("the offer does not add sound after the video:\n%s", offer.SDP)
	}
	if strings.Contains(offer.SDP[audible:], "transport-cc") {
		t.Fatalf("sound takes part in the congestion control of the video:\n%s", offer.SDP)
	}
	v.answer(offer)
	v.awaitOpen()
	v.awaitVideo()
	v.expectSilence()
	sound.expect(t, 0, 0)

	v.turnSound(true)
	first := v.awaitSound()
	if !first.Marker || first.Extension || first.PayloadType != soundPayloadType {
		t.Fatalf("the sound starts with %+v", first.Header)
	}
	expectTone(t, v)
	sound.expect(t, 1, 1)

	v.turnSound(false)
	sound.expect(t, 1, 0)
	time.Sleep(50 * time.Millisecond)
	for len(v.sound) > 0 {
		<-v.sound
	}
	v.expectSilence()

	v.turnSound(true)
	if resumed := v.awaitSound(); !resumed.Marker || resumed.Timestamp-first.Timestamp < soundTicksPerPacket*10 {
		t.Fatalf("the sound resumes with %+v after %+v", resumed.Header, first.Header)
	}
	v.leave()
	sound.expect(t, 2, 0)
}

func expectTone(t *testing.T, v *testViewer) {
	t.Helper()
	decoder, err := opus.NewDecoderWithOutput(audio.SampleRate, audio.Channels)
	must(t, err)
	var energy float64
	previous := v.awaitSound()
	for range 20 {
		packet := v.awaitSound()
		if packet.SequenceNumber != previous.SequenceNumber+1 || packet.Timestamp != previous.Timestamp+soundTicksPerPacket {
			t.Fatalf("%+v follows %+v", packet.Header, previous.Header)
		}
		previous = packet
		samples := make([]float32, soundTicksPerPacket*audio.Channels)
		_, err := decoder.DecodeToFloat32(packet.Payload, samples)
		must(t, err)
		energy = 0
		for _, sample := range samples {
			energy += float64(sample * sample)
		}
	}
	if level := math.Sqrt(energy / (soundTicksPerPacket * audio.Channels)); math.Abs(level-0.141) > 0.03 {
		t.Fatalf("the decoded tone has a level of %.3f", level)
	}
}

func TestSoundAndVideoArriveTogether(t *testing.T) {
	h, _ := startAudibleHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	video := v.awaitVideo()
	v.turnSound(true)
	sound := v.awaitSound()
	if video.SSRC == sound.SSRC {
		t.Fatal("sound and video share a stream")
	}
	for range 50 {
		if next := v.awaitSound(); next.SSRC != sound.SSRC || next.PayloadType != soundPayloadType {
			t.Fatalf("%+v arrived as sound", next.Header)
		}
	}
	for range 200 {
		next := v.awaitVideo()
		if next.SSRC != video.SSRC || next.PayloadType != video.PayloadType || next.SequenceNumber != video.SequenceNumber+1 {
			t.Fatalf("%+v follows %+v as video", next.Header, video.Header)
		}
		video = next
	}
}

func TestViewOnlyViewersMayListen(t *testing.T) {
	h, sound := startAudibleHost(t)
	v := h.newViewer(t, "user-1")
	v.grant.Permissions = []trust.Permission{trust.PermissionView}
	v.connect()
	v.turnSound(true)
	v.awaitSound()
	v.leave()
	sound.expect(t, 1, 0)
}

func TestABrowserWithoutOpusStillGetsVideo(t *testing.T) {
	h, _ := startAudibleHost(t)
	v := h.newViewer(t, "user-1")
	v.isDeaf = true
	v.connect()
	v.turnSound(true)
	v.awaitVideo()
	v.expectSilence()
	v.expectAlive()
}

func TestATakeoverStartsSilent(t *testing.T) {
	h, sound := startAudibleHost(t)
	first := h.newViewer(t, "user-1")
	first.connect()
	first.turnSound(true)
	first.awaitSound()
	second := h.newViewer(t, "user-1")
	second.connect()
	sound.expect(t, 1, 0)
	second.awaitVideo()
	second.expectSilence()
	second.turnSound(true)
	second.awaitSound()
	sound.expect(t, 2, 1)
}

func TestRemovingAccessStopsTheSound(t *testing.T) {
	h, sound := startAudibleHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.turnSound(true)
	v.awaitSound()
	h.manager.RemoveAccess(h.issuer.PublicKey())
	v.expectEnd(protocol.EndAccessRemoved)
	sound.expect(t, 1, 0)
}

func TestLocalSoundStopPreventsAutomaticReconnect(t *testing.T) {
	h, sound := startAudibleHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.turnSound(true)
	v.awaitSound()
	sound.disconnect(audio.ErrStopped)
	v.expectEnd(protocol.EndHostStopped)
	v.comeBack().expectEnd(protocol.EndHostStopped)
	sound.expect(t, 1, 0)
}

func TestMissingSoundIsReportedAndDoesNotDisturbTheVideo(t *testing.T) {
	h, sound := startAudibleHost(t)
	sound.failWith(audio.ErrPermission)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.turnSound(true)
	sound.expect(t, 1, 0)
	eventually(t, "the sound problem", h.hasProblem(ProblemSound, audio.ErrPermission))
	v.awaitVideo()
	v.expectAlive()
	v.turnSound(false)
	eventually(t, "the problem to clear", h.hasProblem(ProblemSound, nil))
}

func (v *testViewer) expectLost() {
	v.t.Helper()
	eventually(v.t, "the viewer to lose its connection", func() bool {
		return v.peer.ConnectionState() == webrtc.PeerConnectionStateClosed
	})
}

func TestNoLongerSharingSoundStopsItAtOnce(t *testing.T) {
	h, sound := startAudibleHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.turnSound(true)
	v.awaitSound()

	h.manager.ShareSound(nil)
	sound.expect(t, 1, 0)
	v.expectLost()
	v.request()
	offer := v.offered()
	if strings.Contains(offer.SDP, "m=audio") {
		t.Fatalf("sound is still offered:\n%s", offer.SDP)
	}
	v.answer(offer)
	v.awaitOpen()
	v.turnSound(true)
	v.awaitVideo()
	v.expectSilence()
	sound.expect(t, 1, 0)

	h.manager.ShareSound(NewSharedSound(sound))
	v.expectLost()
	v.connect()
	v.awaitVideo()
	v.expectSilence()
	v.turnSound(true)
	v.awaitSound()
	sound.expect(t, 2, 1)
}

func TestStoppingSharedSoundDoesNotWaitForABusyManager(t *testing.T) {
	h, sound := startAudibleHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.turnSound(true)
	v.awaitSound()

	busy, release := make(chan struct{}), make(chan struct{})
	h.manager.post(func() {
		close(busy)
		<-release
	})
	defer close(release)
	await(t, busy, "the manager to be busy")
	h.sound.Stop()
	sound.expect(t, 1, 0)
	time.Sleep(50 * time.Millisecond)
	for len(v.sound) > 0 {
		<-v.sound
	}
	v.turnSound(false)
	v.turnSound(true)
	v.expectSilence()
	sound.expect(t, 1, 0)
}

func TestNothingIsSentOnceSharedSoundStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shared := NewSharedSound(&fakeSound{})
		sender, err := newSoundSender(shared, func(error) {}, slog.New(slog.DiscardHandler))
		must(t, err)
		packet := audio.Packet{Data: []byte{1}}
		must(t, sender.send(packet))
		shared.Stop()
		if err := sender.send(packet); !errors.Is(err, context.Canceled) {
			t.Fatalf("a packet was sent after the stop: %v", err)
		}
	})
}

func TestAnUnansweredOfferOfSoundIsWithdrawn(t *testing.T) {
	h, sound := startAudibleHost(t)
	v := h.newViewer(t, "user-1")
	v.request()
	offer := v.offered()
	h.manager.ShareSound(nil)
	v.answer(offer)
	v.connect()
	v.turnSound(true)
	v.awaitVideo()
	v.expectSilence()
	sound.expect(t, 0, 0)
}

func runSound(t *testing.T, source audio.Source) *soundSender {
	t.Helper()
	return runReportedSound(t, source, func(error) {})
}

func runReportedSound(t *testing.T, source audio.Source, report func(error)) *soundSender {
	t.Helper()
	sender, err := newSoundSender(NewSharedSound(source), report, slog.New(slog.DiscardHandler))
	must(t, err)
	go func() { _ = sender.run(t.Context()) }()
	return sender
}

func (f *fakeSound) settle(t *testing.T, starts, running int) {
	t.Helper()
	synctest.Wait()
	if started, active := f.counts(); started != starts || active != running {
		t.Fatalf("%d starts with %d running, want %d with %d", started, active, starts, running)
	}
}

func TestSoundIsRetriedUntilTheDeviceIsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sound := &fakeSound{err: errors.New("no speakers")}
		sender := runSound(t, sound)
		sender.turn(true)
		sound.settle(t, 1, 0)
		time.Sleep(soundRetry)
		sound.settle(t, 2, 0)
		sound.failWith(nil)
		time.Sleep(soundRetry)
		sound.settle(t, 3, 1)
		sound.disconnect(errors.New("the headphones were unplugged"))
		sound.settle(t, 3, 0)
		time.Sleep(soundRetry)
		sound.settle(t, 4, 1)
		sender.turn(false)
		sound.settle(t, 4, 0)
		time.Sleep(2 * soundRetry)
		sound.settle(t, 4, 0)
	})
}

func TestASoundProblemLastsUntilTheSoundIsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		noSpeakers, unplugged := errors.New("no speakers"), errors.New("the headphones were unplugged")
		sound := &fakeSound{err: noSpeakers}
		var problem atomic.Value
		sender := runReportedSound(t, sound, func(err error) { problem.Store([]error{err}) })
		expect := func(want error) {
			t.Helper()
			synctest.Wait()
			if got := problem.Load().([]error)[0]; !errors.Is(got, want) {
				t.Fatalf("reported %v, want %v", got, want)
			}
		}
		sender.turn(true)
		expect(noSpeakers)
		sound.failWith(nil)
		time.Sleep(soundRetry)
		expect(noSpeakers)
		time.Sleep(soundRetry)
		expect(nil)
		sound.disconnect(unplugged)
		expect(unplugged)
		sender.turn(false)
		expect(nil)
	})
}

func TestSoundStoppedOnTheComputerStaysOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sound := &fakeSound{err: audio.ErrStopped}
		sender := runSound(t, sound)
		sender.turn(true)
		sound.settle(t, 1, 0)
		sound.failWith(nil)
		sender.turn(false)
		sender.turn(true)
		time.Sleep(2 * soundRetry)
		sound.settle(t, 1, 0)
	})
}

type stubbornSound struct {
	starts     atomic.Int32
	delivering chan struct{}
	release    chan struct{}
}

func (s *stubbornSound) Capture(ctx context.Context, deliver func(audio.Block)) error {
	s.starts.Add(1)
	for played := 0; ; played += soundTicksPerPacket {
		deliver(audio.Block{Samples: tone.Samples(played, soundTicksPerPacket), EndedAt: time.Now()})
		select {
		case s.delivering <- struct{}{}:
		case <-s.release:
			<-ctx.Done()
			return audio.ErrStopped
		}
	}
}

func TestNothingIsSentAfterTheSoundIsTurnedOff(t *testing.T) {
	sound := &stubbornSound{delivering: make(chan struct{}), release: make(chan struct{})}
	h := startHostSharing(t, protocol.IssuerDevice, sound)
	defer close(sound.release)
	v := h.newViewer(t, "user-1")
	v.connect()
	deliver := func(times int) {
		for range times {
			await(t, sound.delivering, "a delivery")
			time.Sleep(time.Millisecond)
		}
	}
	v.turnSound(true)
	deliver(20)
	v.awaitSound()
	v.turnSound(false)
	eventually(t, "the sound to stop while the computer still delivers it", func() bool {
		for len(v.sound) > 0 {
			<-v.sound
		}
		deliver(50)
		return len(v.sound) == 0
	})
	deliver(50)
	v.expectSilence()
}

type partialSound struct{ moments chan int }

func (p partialSound) Capture(ctx context.Context, deliver func(audio.Block)) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case moments := <-p.moments:
			deliver(audio.Block{Samples: tone.Samples(0, moments), EndedAt: time.Now()})
		}
	}
}

func TestTurningTheSoundOffForgetsAnUnfinishedPacket(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const unfinished = 900
		sound := partialSound{moments: make(chan int)}
		sender := runSound(t, sound)
		sender.turn(true)
		sound.moments <- unfinished
		synctest.Wait()
		sender.turn(false)
		synctest.Wait()
		sender.turn(true)
		sound.moments <- soundTicksPerPacket - 1
		synctest.Wait()
		sender.turn(false)
		synctest.Wait()
		var sent []audio.Packet
		err := sender.packer.Add(t.Context(), audio.Block{
			Samples: tone.Samples(0, soundTicksPerPacket), EndedAt: time.Now(),
		}, func(packet audio.Packet) error {
			sent = append(sent, packet)
			return nil
		})
		must(t, err)
		if len(sent) != 1 || !sent[0].Resumed || sent[0].Timestamp != unfinished+soundTicksPerPacket-1 {
			t.Fatalf("sent %+v", sent)
		}
	})
}

func TestStoppingOnTheComputerOutranksTurningTheSoundOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sound := &stubbornSound{delivering: make(chan struct{}), release: make(chan struct{})}
		sender := runSound(t, sound)
		sender.turn(true)
		<-sound.delivering
		sender.turn(false)
		synctest.Wait()
		close(sound.release)
		synctest.Wait()
		sender.turn(true)
		synctest.Wait()
		if sound.starts.Load() != 1 {
			t.Fatal("the sound came back after being stopped on the computer")
		}
	})
}

func TestTheLastSoundSwitchWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sound := &fakeSound{}
		sender := runSound(t, sound)
		sender.turn(true)
		sender.turn(false)
		synctest.Wait()
		if _, running := sound.counts(); running != 0 {
			t.Fatal("the sound is on after being turned off")
		}
		sender.turn(false)
		sender.turn(true)
		synctest.Wait()
		if _, running := sound.counts(); running != 1 {
			t.Fatal("the sound is off after being turned on")
		}
	})
}

func TestSoundAndVideoKeepTheirOwnWriters(t *testing.T) {
	const packets, videoSSRC, soundSSRC = 500, 1, 2
	bindVideo := func(estimator *usageEstimator, writer interceptor.RTPWriter) interceptor.RTPWriter {
		return estimator.AddStream(&interceptor.StreamInfo{SSRC: videoSSRC, MimeType: webrtc.MimeTypeH264}, writer)
	}
	bindSound := func(estimator *usageEstimator, writer interceptor.RTPWriter) interceptor.RTPWriter {
		return estimator.AddStream(&interceptor.StreamInfo{SSRC: soundSSRC, MimeType: webrtc.MimeTypeOpus}, writer)
	}
	for _, soundFirst := range []bool{false, true} {
		inner, err := gcc.NewSendSideBWE(gcc.SendSideBWEPacer(&directPacer{}))
		must(t, err)
		estimator := newUsageEstimator(inner)
		received := map[uint32]*atomic.Int32{videoSSRC: {}, soundSSRC: {}}
		output := func(ssrc uint32) interceptor.RTPWriter {
			return interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, _ interceptor.Attributes) (int, error) {
				if header.SSRC != ssrc {
					t.Errorf("a packet of stream %d went to the writer of stream %d", header.SSRC, ssrc)
				}
				received[ssrc].Add(1)
				return len(payload), nil
			})
		}
		var video, sound interceptor.RTPWriter
		if soundFirst {
			sound = bindSound(estimator, output(soundSSRC))
		}
		video = bindVideo(estimator, output(videoSSRC))
		if !soundFirst {
			sound = bindSound(estimator, output(soundSSRC))
		}
		var writing sync.WaitGroup
		for ssrc, writer := range map[uint32]interceptor.RTPWriter{videoSSRC: video, soundSSRC: sound} {
			writing.Go(func() {
				for sequence := range uint16(packets) {
					header := &rtp.Header{Version: 2, SSRC: ssrc, SequenceNumber: sequence}
					if _, err := writer.Write(header, make([]byte, 200), nil); err != nil {
						t.Error(err)
					}
				}
			})
		}
		writing.Wait()
		if v, s := received[videoSSRC].Load(), received[soundSSRC].Load(); v != packets || s != packets {
			t.Errorf("%d video and %d sound packets were sent", v, s)
		}
		must(t, estimator.Close())
	}
}

type countingEstimator struct {
	fixedEstimator
	streams int
}

func (f *countingEstimator) AddStream(_ *interceptor.StreamInfo, writer interceptor.RTPWriter) interceptor.RTPWriter {
	f.streams++
	return writer
}

func TestSoundIsNotCountedAsVideo(t *testing.T) {
	inner := &countingEstimator{}
	estimator := newUsageEstimator(inner)
	sent := 0
	writer := interceptor.RTPWriterFunc(func(_ *rtp.Header, payload []byte, _ interceptor.Attributes) (int, error) {
		sent++
		return len(payload), nil
	})
	write := func(mimeType string) {
		bound := estimator.AddStream(&interceptor.StreamInfo{MimeType: mimeType}, writer)
		_, err := bound.Write(&rtp.Header{Version: 2}, make([]byte, 500), nil)
		must(t, err)
	}
	write(webrtc.MimeTypeOpus)
	if inner.streams != 0 || estimator.sent.rate(time.Now()) != 0 || sent != 1 {
		t.Fatal("sound reached the bandwidth estimate of the video")
	}
	write(webrtc.MimeTypeH264)
	if inner.streams != 1 || estimator.sent.rate(time.Now()) == 0 || sent != 2 {
		t.Fatal("video did not reach its bandwidth estimate")
	}
}
