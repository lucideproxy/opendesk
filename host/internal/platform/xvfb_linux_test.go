package platform_test

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/x11"
)

func privateDesktop(t *testing.T) *x11.Display {
	t.Helper()
	for _, program := range []string{"Xvfb", "ffmpeg", "xdotool"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skipf("needs %s for the isolated desktop test", program)
		}
	}
	file := filepath.Join(t.TempDir(), "Xauthority")
	cookie := make([]byte, 16)
	rand.Read(cookie)
	data := []byte{0xff, 0xff}
	for _, field := range [][]byte{nil, nil, []byte("MIT-MAGIC-COOKIE-1"), cookie} {
		data = binary.BigEndian.AppendUint16(data, uint16(len(field)))
		data = append(data, field...)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "Xvfb", "-displayfd", "3", "-screen", "0", "800x600x24", "-noreset", "-nolisten", "tcp", "-auth")
	cmd.Args = append(cmd.Args, file)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = time.Second
	cmd.ExtraFiles = []*os.File{writer}
	err = cmd.Start()
	if closeErr := writer.Close(); closeErr != nil {
		t.Error(closeErr)
	}
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		if err := cmd.Wait(); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("Xvfb exited unexpectedly: %v", err)
		}
	})
	if err := reader.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	name := bufio.NewScanner(reader)
	if !name.Scan() {
		t.Fatalf("Xvfb did not start: %v", name.Err())
	}
	number, err := strconv.Atoi(name.Text())
	if err != nil || number < 0 {
		t.Fatalf("invalid Xvfb display: %v", err)
	}
	t.Setenv("XDG_SESSION_TYPE", "x11")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("WAYLAND_SOCKET", "")
	t.Setenv("XAUTHORITY", file)
	t.Setenv("DISPLAY", ":"+strconv.Itoa(number))
	display, err := x11.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(display.Close)
	return display
}
