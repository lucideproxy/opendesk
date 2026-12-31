package linux

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/h264"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

type encoder struct {
	ctx             context.Context
	wanted, running pipeline.EncoderSettings
	started         time.Time
	sent            bool
	process         *process
	stream          *h264.Stream
}

func (e *encoder) open() error {
	settings := e.wanted
	profile, transform := "baseline", "0"
	if settings.Profile == media.ProfileHigh {
		profile, transform = "high", "1"
	}
	rate := strconv.Itoa(settings.Kbps) + "k"
	args := []string{
		"-f", "rawvideo", "-pixel_format", "nv12", "-video_size", dimensions(settings.Size),
		"-framerate", strconv.Itoa(settings.FPS), "-i", "pipe:0",
		"-map", "0:v", "-c:v", "libx264", "-profile:v", profile, "-preset", "ultrafast", "-tune", "zerolatency",
		"-x264-params", "8x8dct=" + transform + ":repeat-headers=1:ref=1:scenecut=0",
		"-b:v", rate, "-maxrate", rate, "-bufsize", strconv.Itoa(max(1, settings.Kbps*4/settings.FPS)) + "k",
		"-g", strconv.Itoa(10 * settings.FPS),
		"-f", "tee", "[f=framecrc:flush_packets=1]pipe:3|[f=h264:flush_packets=1]pipe:1",
	}
	p, err := startFFmpeg(e.ctx, []string{"LC_ALL=C"}, args, true)
	if err != nil {
		return err
	}
	e.process, e.running, e.started, e.sent = p, settings, time.Now(), false
	e.stream = h264.NewStream(settings.Size, settings.Profile, func() ([]byte, error) {
		return nil, errors.New("FFmpeg omitted the H.264 parameter sets")
	})
	return nil
}

func dimensions(size media.Size) string { return fmt.Sprintf("%dx%d", size.Width, size.Height) }

func (e *encoder) SetRate(kbps, fps int) error {
	e.wanted.Kbps, e.wanted.FPS = kbps, fps
	return nil
}

func (e *encoder) needsRestart() bool {
	if e.wanted == e.running {
		return false
	}
	if e.wanted.FPS != e.running.FPS || e.wanted.Kbps*4 <= e.running.Kbps*3 {
		return true
	}
	age := time.Since(e.started)
	if e.wanted.Kbps < e.running.Kbps {
		return age >= 3*time.Second && e.wanted.Kbps*10 <= e.running.Kbps*9
	}
	return age >= 5*time.Second && e.wanted.Kbps*10 >= e.running.Kbps*13
}

func (e *encoder) Encode(shown *surface.Surface, forceKeyframe bool) (pipeline.AccessUnit, error) {
	if forceKeyframe && e.sent || e.needsRestart() {
		e.Close()
		if err := e.open(); err != nil {
			return pipeline.AccessUnit{}, err
		}
	}
	image, err := shown.Image()
	if err != nil {
		return pipeline.AccessUnit{}, err
	}
	packet, err := e.process.encode(image.Data)
	if err != nil {
		err = e.process.stop(err)
		e.process = nil
		return pipeline.AccessUnit{}, err
	}
	data, key, err := e.stream.AccessUnit(packet)
	if err != nil {
		return pipeline.AccessUnit{}, fmt.Errorf("read the H.264 frame: %w", err)
	}
	e.sent = true
	return pipeline.AccessUnit{Data: data, Keyframe: key}, nil
}

func (p *process) encode(pixels []byte) ([]byte, error) {
	timer := time.AfterFunc(processTimeout, p.cancel)
	defer timer.Stop()
	if _, err := p.input.Write(pixels); err != nil {
		return nil, fmt.Errorf("send image to encoder: %w", err)
	}
	size, err := packetSize(p.packets)
	if err != nil {
		return nil, fmt.Errorf("read encoded frame length: %w", err)
	}
	packet := make([]byte, size)
	if _, err := io.ReadFull(p.output, packet); err != nil {
		return nil, fmt.Errorf("read encoded frame: %w", err)
	}
	return packet, nil
}

func packetSize(lines *bufio.Scanner) (int, error) {
	const largestPacket = 32 << 20
	for lines.Scan() {
		line := lines.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.SplitN(line, ",", 6)
		if len(fields) == 6 && fields[0] == "0" {
			size, err := strconv.Atoi(strings.TrimSpace(fields[4]))
			if err == nil && size > 0 && size <= largestPacket {
				return size, nil
			}
		}
		return 0, errors.New("invalid FFmpeg framecrc record")
	}
	return 0, errors.Join(io.ErrUnexpectedEOF, lines.Err())
}

func (e *encoder) Close() {
	if e.process != nil {
		e.process.close()
		e.process = nil
	}
}
