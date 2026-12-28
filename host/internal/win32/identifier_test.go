//go:build windows

package win32

import (
	"strings"
	"testing"
)

func TestIdentifiersReadLikeTheyArePrinted(t *testing.T) {
	const text = "bf94c121-5b05-4e6f-8000-ba598961414d"
	identifier := Identifier(text)
	if got := strings.ToLower(identifier.String()); got != "{"+text+"}" {
		t.Fatalf("got %s", got)
	}
}
