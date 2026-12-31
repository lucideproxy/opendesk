package linux

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func (i *injector) Text(text string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.display == nil {
		return errClosed
	}
	if !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) {
		return errors.New("invalid text input")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "xdotool", "type", "--delay", "1", "--file", "-")
	cmd.Env = i.display.Environment()
	cmd.Stdin = strings.NewReader(text)
	defer i.display.DiscardEvents()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("type text on the X11 desktop: %w", err)
	}
	return nil
}
