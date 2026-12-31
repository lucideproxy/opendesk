package session

import (
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/sdp/v3"
)

const (
	lowestTarget         = estimatorKbps * bitsPerKilobit
	provenHeadroom       = 2
	growthPerSecond      = 1.08
	rememberedPackets    = 250
	lateFeedbackDecrease = 0.85
	lateFeedbackInterval = 500 * time.Millisecond
)

type usageEstimator struct {
	cc.BandwidthEstimator
	sent         sendMeter
	lastSequence atomic.Uint32

	lock      sync.Mutex
	target    int
	held      bool
	updatedAt time.Time
	loweredAt time.Time
	onChange  func(bitrate int)
}

func newUsageEstimator(estimator cc.BandwidthEstimator) *usageEstimator {
	return &usageEstimator{BandwidthEstimator: estimator, target: estimator.GetTargetBitrate()}
}

func (e *usageEstimator) AddStream(info *interceptor.StreamInfo, writer interceptor.RTPWriter) interceptor.RTPWriter {
	if isSound(info) {
		return writer
	}
	next, extensionID := e.BandwidthEstimator.AddStream(info, writer), sequenceExtension(info)
	return interceptor.RTPWriterFunc(
		func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
			var extension rtp.TransportCCExtension
			if extension.Unmarshal(header.GetExtension(extensionID)) == nil {
				e.lastSequence.Store(uint32(extension.TransportSequence))
			}
			e.sent.add(header.MarshalSize()+len(payload), time.Now())
			return next.Write(header, payload, attributes)
		})
}

func sequenceExtension(info *interceptor.StreamInfo) uint8 {
	for _, extension := range info.RTPHeaderExtensions {
		if extension.URI == sdp.TransportCCURI {
			return uint8(extension.ID)
		}
	}
	return 0
}

func (e *usageEstimator) WriteRTCP(packets []rtcp.Packet, attributes interceptor.Attributes) error {
	now := time.Now()
	sending := e.sent.rate(now)
	if sending < min(lowestTarget, e.GetTargetBitrate()/provenHeadroom) {
		return nil
	}
	if err := e.BandwidthEstimator.WriteRTCP(packets, attributes); err != nil {
		return err
	}
	previous, target, changed := e.update(sending, slices.ContainsFunc(packets, e.isTooLate), now)
	if target != previous && changed != nil {
		changed(target)
	}
	return nil
}

func (e *usageEstimator) GetTargetBitrate() int {
	e.lock.Lock()
	defer e.lock.Unlock()
	return e.target
}

func (e *usageEstimator) OnTargetBitrateChange(changed func(bitrate int)) {
	e.lock.Lock()
	defer e.lock.Unlock()
	e.onChange = changed
}

func (e *usageEstimator) isTooLate(packet rtcp.Packet) bool {
	feedback, ok := packet.(*rtcp.TransportLayerCC)
	if !ok {
		return false
	}
	newest := feedback.BaseSequenceNumber + feedback.PacketStatusCount - 1
	return uint16(e.lastSequence.Load())-newest >= rememberedPackets
}

func (e *usageEstimator) update(sending int, late bool, now time.Time) (previous, target int, changed func(int)) {
	e.lock.Lock()
	defer e.lock.Unlock()
	previous = e.target
	estimate := e.BandwidthEstimator.GetTargetBitrate()
	switch {
	case late && now.Sub(e.loweredAt) >= lateFeedbackInterval:
		e.target = max(lowestTarget, int(lateFeedbackDecrease*float64(min(e.target, estimate, sending))))
		e.loweredAt = now
	case late || estimate <= e.target:
		e.target = min(e.target, estimate)
	default:
		e.target = max(e.target, min(e.reachable(estimate, now), sending*provenHeadroom))
	}
	e.held, e.updatedAt = e.target < estimate, now
	return previous, e.target, e.onChange
}

func (e *usageEstimator) reachable(estimate int, now time.Time) int {
	if !e.held {
		return estimate
	}
	elapsed := min(now.Sub(e.updatedAt), time.Second)
	return min(estimate, int(float64(e.target)*math.Pow(growthPerSecond, elapsed.Seconds())))
}
