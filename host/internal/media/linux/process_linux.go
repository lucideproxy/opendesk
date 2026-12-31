package linux

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const processTimeout = 3 * time.Second

type process struct {
	cmd     *exec.Cmd
	cancel  context.CancelFunc
	input   io.WriteCloser
	output  io.ReadCloser
	lengths *os.File
	packets *bufio.Scanner
	problem diagnostic
}

type diagnostic struct{ strings.Builder }

func (d *diagnostic) Write(data []byte) (int, error) {
	const limit = 1024
	if d.Len() < limit {
		d.Builder.Write(data[:min(len(data), limit-d.Len())])
	}
	return len(data), nil
}

func startFFmpeg(ctx context.Context, environment, args []string, encode bool) (*process, error) {
	ctx, cancel := context.WithCancel(ctx)
	p := &process{cancel: cancel}
	p.cmd = exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-probesize", "32", "-analyzeduration", "1")
	p.cmd.Args = append(p.cmd.Args, args...)
	p.cmd.Env, p.cmd.Stderr = environment, &p.problem
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	p.cmd.WaitDelay = time.Second
	if err := p.start(encode); err != nil {
		cancel()
		if p.lengths != nil {
			err = errors.Join(err, p.lengths.Close())
		}
		return nil, fmt.Errorf("start FFmpeg: %w", err)
	}
	return p, nil
}

func (p *process) start(encode bool) (err error) {
	if encode {
		var writer *os.File
		p.lengths, writer, err = os.Pipe()
		if err != nil {
			return err
		}
		defer func() {
			if err := writer.Close(); err != nil {
				slog.Warn("close FFmpeg packet information pipe", "error", err)
			}
		}()
		p.packets = bufio.NewScanner(p.lengths)
		p.cmd.ExtraFiles = []*os.File{writer}
		if p.input, err = p.cmd.StdinPipe(); err != nil {
			return err
		}
	}
	if p.output, err = p.cmd.StdoutPipe(); err != nil {
		if p.input != nil {
			err = errors.Join(err, p.input.Close())
		}
		return err
	}
	return p.cmd.Start()
}

func (p *process) stop(cause error) error {
	p.cancel()
	err := p.cmd.Wait()
	if p.lengths != nil {
		cause = errors.Join(cause, p.lengths.Close())
	}
	if cause == nil {
		return nil
	}
	if message := strings.TrimSpace(p.problem.String()); message != "" {
		return fmt.Errorf("FFmpeg: %s: %w", message, cause)
	}
	return fmt.Errorf("FFmpeg stopped: %w", errors.Join(cause, err))
}

func (p *process) close() {
	if err := p.stop(nil); err != nil {
		slog.Warn("stop FFmpeg", "error", err)
	}
}
