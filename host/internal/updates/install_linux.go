package updates

import (
	"context"
	"errors"
	"fmt"
)

func RequiresConfirmation() bool { return true }

func Install(context.Context, string) error {
	return fmt.Errorf("automatic installation on Linux: %w", errors.ErrUnsupported)
}
