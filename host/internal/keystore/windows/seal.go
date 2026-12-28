//go:build windows

package windows

import (
	"bytes"
	"errors"
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/keystore"
	"golang.org/x/sys/windows"
)

const purpose = "dev.opendesk.host/"

var beyondRecovery = []error{
	windows.ERROR_INVALID_DATA,
	windows.ERROR_FILE_NOT_FOUND,
	windows.Errno(windows.NTE_BAD_KEY_STATE),
}

func seal(name string, value []byte) ([]byte, error) {
	var sealed windows.DataBlob
	err := windows.CryptProtectData(blob(value), nil, blob([]byte(purpose+name)), 0, nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN, &sealed)
	if err != nil {
		return nil, fmt.Errorf("encrypt for this account: %w", err)
	}
	return take(sealed)
}

func unseal(name string, sealed []byte) ([]byte, error) {
	if len(sealed) == 0 {
		return nil, fmt.Errorf("%w: the file is empty", keystore.ErrUnreadable)
	}
	var value windows.DataBlob
	err := windows.CryptUnprotectData(blob(sealed), nil, blob([]byte(purpose+name)), 0, nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN, &value)
	for _, permanent := range beyondRecovery {
		if errors.Is(err, permanent) {
			return nil, fmt.Errorf("%w: %w", keystore.ErrUnreadable, err)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("decrypt for this account: %w", err)
	}
	return take(value)
}

func blob(data []byte) *windows.DataBlob {
	content := data
	if len(content) == 0 {
		content = []byte{0}
	}
	return &windows.DataBlob{Size: uint32(len(data)), Data: &content[0]}
}

func take(output windows.DataBlob) ([]byte, error) {
	taken := bytes.Clone(unsafe.Slice(output.Data, output.Size))
	if _, err := windows.LocalFree(windows.Handle(unsafe.Pointer(output.Data))); err != nil {
		return nil, fmt.Errorf("free the result: %w", err)
	}
	return taken, nil
}
