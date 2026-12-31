package audio

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/pion/opus"
)

const (
	Bitrate = 128_000

	momentsPerPacket   = SampleRate / 50
	samplesPerPacket   = momentsPerPacket * Channels
	largestPacket      = 1_275
	complexity         = 10
	quietPacketsSent   = 10
	longestGap         = 60 * time.Millisecond
	inaudibleAmplitude = 1.0 / (1 << 16)
)

type Packet struct {
	Data      []byte
	Timestamp uint32
	Resumed   bool
}

type Packer struct {
	encoder    *opus.Encoder
	pending    []float32
	timestamp  uint32
	heardUntil time.Time
	quiet      int
	paused     bool
}

func NewPacker() (*Packer, error) {
	encoder, err := opus.NewEncoder(
		opus.WithChannels(Channels), opus.WithBitrate(Bitrate), opus.WithComplexity(complexity),
	)
	if err != nil {
		return nil, fmt.Errorf("create the sound encoder: %w", err)
	}
	return &Packer{encoder: encoder, quiet: quietPacketsSent, paused: true}, nil
}

func (p *Packer) Add(ctx context.Context, block Block, send func(Packet) error) error {
	p.skipGapBefore(block)
	p.pending = append(p.pending, block.Samples...)
	used := 0
	defer func() {
		p.pending = append(p.pending[:0], p.pending[used:]...)
		if ctx.Err() != nil {
			p.Discard()
		}
	}()
	for len(p.pending)-used >= samplesPerPacket {
		if err := ctx.Err(); err != nil {
			return err
		}
		next := p.pending[used : used+samplesPerPacket]
		used += samplesPerPacket
		if err := p.pack(ctx, next, send); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (p *Packer) Discard() {
	p.timestamp += uint32(len(p.pending) / Channels)
	p.pending = p.pending[:0]
	p.paused = true
}

func (p *Packer) skipGapBefore(block Block) {
	gap, isFirst := block.startedAt().Sub(p.heardUntil), p.heardUntil.IsZero()
	p.heardUntil = block.EndedAt
	if isFirst || gap <= longestGap {
		return
	}
	p.Discard()
	p.timestamp += uint32(MomentsIn(gap))
}

func (p *Packer) pack(ctx context.Context, samples []float32, send func(Packet) error) error {
	packet := Packet{Timestamp: p.timestamp, Resumed: p.paused}
	p.timestamp += momentsPerPacket
	if slices.ContainsFunc(samples, isAudible) {
		p.quiet = 0
	} else if p.quiet++; p.quiet > quietPacketsSent {
		p.paused = true
		return nil
	}
	for index, sample := range samples {
		samples[index] = limited(sample)
	}
	data := make([]byte, largestPacket)
	size, err := p.encoder.EncodeFloat32(samples, data)
	if err != nil {
		return fmt.Errorf("encode sound: %w", err)
	}
	if err := ctx.Err(); err != nil {
		p.paused = true
		return err
	}
	packet.Data, p.paused = data[:size], false
	return send(packet)
}

func isAudible(sample float32) bool {
	return sample > inaudibleAmplitude || sample < -inaudibleAmplitude
}

func limited(sample float32) float32 {
	if math.IsNaN(float64(sample)) {
		return 0
	}
	return min(max(sample, -1), 1)
}
