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

const typingLimit = 2 * time.Second

func (i *injector) Text(text string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.display == nil {
		return errClosed
	}
	if !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) {
		return errors.New("invalid text input")
	}
	deadline := time.Now().Add(typingLimit)
	ctx, cancel := context.WithDeadline(i.typing, deadline)
	defer cancel()
	defer i.display.DiscardEvents()
	if err := typeInPieces(ctx, text, func(piece string) error { return i.typePiece(piece, deadline) }); err != nil {
		return fmt.Errorf("type text on the X11 desktop: %w", err)
	}
	return nil
}

func (i *injector) typePiece(piece string, deadline time.Time) error {
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, "xdotool", "type", "--delay", "1", "--file", "-")
	cmd.Env = i.display.Environment()
	cmd.Stdin = strings.NewReader(piece)
	return cmd.Run()
}

func (i *injector) Interrupt() { i.stopTyping() }
