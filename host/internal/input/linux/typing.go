package linux

import (
	"context"
	"slices"
)

const pieceLength = 32

func typeInPieces(ctx context.Context, text string, typePiece func(piece string) error) error {
	for piece := range slices.Chunk([]rune(text), pieceLength) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := typePiece(string(piece)); err != nil {
			return err
		}
	}
	return nil
}
