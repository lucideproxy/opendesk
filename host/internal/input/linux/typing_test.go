package linux

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestAllTextIsTypedInOrder(t *testing.T) {
	text := strings.Repeat("Zoë 👋🏽 ", 40)
	var pieces []string
	err := typeInPieces(t.Context(), text, func(piece string) error {
		pieces = append(pieces, piece)
		return nil
	})
	if err != nil || strings.Join(pieces, "") != text {
		t.Fatalf("typed %q, %v", pieces, err)
	}
	for _, piece := range pieces {
		if length := len([]rune(piece)); length > pieceLength {
			t.Fatalf("typed %d characters at once", length)
		}
	}
}

func TestAnInterruptionStopsAfterThePieceBeingTyped(t *testing.T) {
	ctx, interrupt := context.WithCancel(t.Context())
	typed := 0
	err := typeInPieces(ctx, strings.Repeat("a", 10*pieceLength), func(string) error {
		if typed++; typed == 2 {
			interrupt()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || typed != 2 {
		t.Fatalf("typed %d pieces, %v", typed, err)
	}
}

func TestAPieceThatFailsEndsTheText(t *testing.T) {
	broken, typed := errors.New("xdotool failed"), 0
	err := typeInPieces(t.Context(), strings.Repeat("a", 3*pieceLength), func(string) error {
		typed++
		return broken
	})
	if !errors.Is(err, broken) || typed != 1 {
		t.Fatalf("typed %d pieces, %v", typed, err)
	}
}
