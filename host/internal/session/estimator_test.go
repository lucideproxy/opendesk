package session

import (
	"math"
	"math/rand/v2"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/sdp/v3"
)

const (
	linkDelay        = 20 * time.Millisecond
	feedbackInterval = 50 * time.Millisecond
	simulationStep   = time.Millisecond
	busyFrameEvery   = 16 * simulationStep
	quietFrameBytes  = 400
	viewerLimitKbps  = 20_000
)

type arrivedPacket struct {
	sequence uint16
	at       time.Time
}

type sentFeedback struct {
	packets []rtcp.Packet
	at      time.Time
}

type fakeLink struct {
	kbps      int
	buffer    time.Duration
	jitter    time.Duration
	random    *rand.PCG
	started   time.Time
	freeAt    time.Time
	lastAt    time.Time
	arrivals  []arrivedPacket
	reports   []sentFeedback
	received  *twcc.Recorder
	sent      int
	lost      int
	delivered []byte
	writer    interceptor.RTPWriter
	reader    interceptor.RTCPReader
	estimator cc.BandwidthEstimator
	sequence  uint16
	governor  *bitrateGovernor
}

func newFakeLink(t *testing.T, kbps int, buffer, jitter time.Duration, seed uint64) *fakeLink {
	t.Helper()
	link := &fakeLink{
		kbps: kbps, buffer: buffer, jitter: jitter, random: rand.NewPCG(seed, seed),
		started: time.Now(), received: twcc.NewRecorder(1), governor: newBitrateGovernor(func(int) {}),
	}
	link.governor.setLimit(viewerLimitKbps)
	registry, err := newInterceptors(func(estimator cc.BandwidthEstimator) { link.estimator = estimator })
	must(t, err)
	chain, err := registry.Build("")
	must(t, err)
	t.Cleanup(func() { must(t, chain.Close()) })
	link.estimator.OnTargetBitrateChange(func(int) {
		link.governor.setEstimate(link.estimator.GetTargetBitrate() / bitsPerKilobit)
	})
	link.writer = chain.BindLocalStream(&interceptor.StreamInfo{
		SSRC: 1, RTPHeaderExtensions: []interceptor.RTPHeaderExtension{{URI: sdp.TransportCCURI, ID: 1}},
	}, interceptor.RTPWriterFunc(link.carry))
	link.reader = chain.BindRTCPReader(interceptor.RTCPReaderFunc(
		func(buffer []byte, attributes interceptor.Attributes) (int, interceptor.Attributes, error) {
			return copy(buffer, link.delivered), attributes, nil
		}))
	return link
}

func (l *fakeLink) exponential() float64 {
	return -math.Log1p(-float64(l.random.Uint64()>>11) / (1 << 53))
}

func (l *fakeLink) carry(header *rtp.Header, payload []byte, _ interceptor.Attributes) (int, error) {
	now, size := time.Now(), header.MarshalSize()+len(payload)
	l.sent++
	var extension rtp.TransportCCExtension
	if err := extension.Unmarshal(header.GetExtension(1)); err != nil {
		return 0, err
	}
	if l.freeAt.Before(now) {
		l.freeAt = now
	}
	if l.freeAt.Sub(now) > l.buffer {
		l.lost++
		return size, nil
	}
	l.freeAt = l.freeAt.Add(time.Duration(size*bitsPerByte) * time.Millisecond / time.Duration(l.kbps))
	at := l.freeAt.Add(linkDelay + time.Duration(l.exponential()*float64(l.jitter)))
	if at.Before(l.lastAt) {
		at = l.lastAt
	}
	l.lastAt = at
	l.arrivals = append(l.arrivals, arrivedPacket{extension.TransportSequence, at})
	return size, nil
}

func (l *fakeLink) send(t *testing.T, bytes int) {
	t.Helper()
	for ; bytes > 0; bytes -= maxPayloadBytes {
		l.sequence++
		header := &rtp.Header{Version: 2, SSRC: 1, SequenceNumber: l.sequence}
		_, err := l.writer.Write(header, make([]byte, min(bytes, maxPayloadBytes)), interceptor.Attributes{})
		must(t, err)
	}
}

func (l *fakeLink) step(t *testing.T) {
	t.Helper()
	time.Sleep(simulationStep)
	now := time.Now()
	for len(l.arrivals) > 0 && !l.arrivals[0].at.After(now) {
		l.received.Record(1, l.arrivals[0].sequence, l.arrivals[0].at.Sub(l.started).Microseconds())
		l.arrivals = l.arrivals[1:]
	}
	if now.Sub(l.started)%feedbackInterval == 0 {
		if packets := l.received.BuildFeedbackPacket(); len(packets) > 0 {
			l.reports = append(l.reports, sentFeedback{packets, now.Add(linkDelay)})
		}
	}
	for len(l.reports) > 0 && !l.reports[0].at.After(now) {
		delivered, err := rtcp.Marshal(l.reports[0].packets)
		must(t, err)
		l.reports, l.delivered = l.reports[1:], delivered
		_, _, err = l.reader.Read(make([]byte, len(delivered)), nil)
		must(t, err)
		synctest.Wait()
	}
}

func (l *fakeLink) busy(t *testing.T, duration time.Duration) (loss float64) {
	t.Helper()
	sent, lost := l.sent, l.lost
	for elapsed := time.Duration(0); elapsed < duration; elapsed += simulationStep {
		if elapsed%busyFrameEvery == 0 {
			l.send(t, l.governor.current()*int(busyFrameEvery/simulationStep)/bitsPerByte)
		}
		l.step(t)
	}
	return float64(l.lost-lost) / float64(l.sent-sent)
}

func (l *fakeLink) quiet(t *testing.T, frameEvery, duration time.Duration) {
	t.Helper()
	for elapsed := time.Duration(0); elapsed < duration; elapsed += simulationStep {
		if elapsed%frameEvery == 0 {
			l.send(t, quietFrameBytes)
		}
		l.step(t)
	}
}

func TestAQuietScreenDoesNotOverloadTheLinkAfterwards(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		link := newFakeLink(t, 5_000, 100*time.Millisecond, time.Millisecond, 1)
		link.busy(t, 10*time.Second)
		settled := link.governor.current()
		link.quiet(t, 500*time.Millisecond, 30*time.Second)
		if kbps := link.governor.current(); kbps != settled {
			t.Errorf("the bitrate went from %d to %d kbps without being used", settled, kbps)
		}
		if loss := link.busy(t, 10*time.Second); loss > 0.05 {
			t.Errorf("lost %.0f%% of the packets at %d kbps", loss*100, link.governor.current())
		}
	})
}

func TestJitterOnAQuietScreenDoesNotLowerTheBitrate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		link := newFakeLink(t, 1_000_000, 100*time.Millisecond, 10*time.Millisecond, 1)
		link.busy(t, 5*time.Second)
		settled := link.governor.current()
		link.quiet(t, busyFrameEvery, 20*time.Second)
		if kbps := link.governor.current(); kbps < settled*3/4 {
			t.Errorf("the bitrate fell from %d to %d kbps", settled, kbps)
		}
	})
}

type fixedEstimator struct {
	cc.BandwidthEstimator
	target int
}

func (f *fixedEstimator) GetTargetBitrate() int { return f.target }

func (f *fixedEstimator) WriteRTCP([]rtcp.Packet, interceptor.Attributes) error { return nil }

func TestFeedbackThatComesTooLateLowersTheBitrate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		estimator := newUsageEstimator(&fixedEstimator{target: 20_000_000})
		estimator.lastSequence.Store(100)
		deliver := func(newest uint16) int {
			estimator.sent.add(20_000_000/bitsPerByte, time.Now())
			must(t, estimator.WriteRTCP([]rtcp.Packet{
				&rtcp.TransportLayerCC{BaseSequenceNumber: newest - 9, PacketStatusCount: 10},
			}, nil))
			return estimator.GetTargetBitrate()
		}
		onTime, late := uint16(100), uint16(100)
		onTime -= rememberedPackets - 1
		late -= rememberedPackets
		if target := deliver(onTime); target != 20_000_000 {
			t.Fatalf("the target became %d for feedback that was in time", target)
		}
		for _, want := range []int{17_000_000, 14_450_000} {
			if target := deliver(late); target != want {
				t.Fatalf("the target became %d instead of %d", target, want)
			}
			if target := deliver(late); target != want {
				t.Fatalf("the target fell to %d before the change could show", target)
			}
			time.Sleep(lateFeedbackInterval)
		}
	})
}

func TestSendRateCoversTheLastHalfSecond(t *testing.T) {
	meter, now := &sendMeter{}, time.Unix(1_800_000_000, 0)
	meter.add(25_000, now)
	meter.add(25_000, now.Add(300*time.Millisecond))
	for after, want := range map[time.Duration]int{
		450 * time.Millisecond: 800_000, 500 * time.Millisecond: 400_000, time.Minute: 0,
	} {
		copied := &sendMeter{bytes: meter.bytes, latest: meter.latest}
		if rate := copied.rate(now.Add(after)); rate != want {
			t.Errorf("the rate after %s is %d, want %d", after, rate, want)
		}
	}
}
