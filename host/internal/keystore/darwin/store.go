//go:build darwin

package darwin

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework CoreFoundation -framework Security
#include <stdlib.h>
#include "keychain.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/keystore"
)

const Service = "dev.dididesk.host"

type Store struct{ service string }

var _ keystore.Store = (*Store)(nil)

func New(service string) (*Store, error) {
	if service == "" {
		return nil, errors.New("keychain service name is empty")
	}
	if status := C.keychainDisableInteraction(); status != C.errSecSuccess {
		return nil, fmt.Errorf("disable keychain prompts: %w", statusError(status))
	}
	return &Store{service: service}, nil
}

func (s *Store) Get(name string) ([]byte, error) {
	var value []byte
	err := s.withItem(name, func(service, account *C.char) error {
		var data C.CFDataRef
		switch status := C.keychainRead(service, account, &data); status {
		case C.errSecSuccess:
			defer C.CFRelease(C.CFTypeRef(data))
			value = C.GoBytes(unsafe.Pointer(C.CFDataGetBytePtr(data)), C.int(C.CFDataGetLength(data)))
			return nil
		case C.errSecItemNotFound:
			return keystore.ErrNotFound
		case C.errSecAuthFailed:
			return fmt.Errorf("%w: %w", keystore.ErrOtherBuild, statusError(status))
		default:
			return statusError(status)
		}
	})
	if err != nil {
		return nil, fmt.Errorf("read %q from the keychain: %w", name, err)
	}
	return value, nil
}

func (s *Store) Set(name string, value []byte) error {
	err := s.withItem(name, func(service, account *C.char) error {
		bytes := unsafe.Pointer(unsafe.SliceData(value))
		length := C.size_t(len(value))
		if len(value) == 0 {
			if status := C.keychainDelete(service, account); status != C.errSecSuccess && status != C.errSecItemNotFound {
				return statusError(status)
			}
		} else if status := C.keychainUpdate(service, account, bytes, length); status != C.errSecItemNotFound {
			return statusError(status)
		}
		return statusError(C.keychainAdd(service, account, bytes, length))
	})
	if err != nil {
		return fmt.Errorf("write %q to the keychain: %w", name, err)
	}
	return nil
}

func (s *Store) Delete(name string) error {
	err := s.withItem(name, func(service, account *C.char) error {
		if status := C.keychainDelete(service, account); status != C.errSecItemNotFound {
			return statusError(status)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("delete %q from the keychain: %w", name, err)
	}
	return nil
}

func (s *Store) withItem(name string, use func(service, account *C.char) error) error {
	if name == "" {
		return errors.New("secret name is empty")
	}
	service, account := C.CString(s.service), C.CString(name)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(account))
	return use(service, account)
}

func interactionAllowed() (bool, error) {
	var allowed C.Boolean
	err := statusError(C.keychainInteractionAllowed(&allowed))
	return allowed != 0, err
}

func statusError(status C.OSStatus) error {
	if status == C.errSecSuccess {
		return nil
	}
	message := C.SecCopyErrorMessageString(status, nil)
	if message == 0 {
		return fmt.Errorf("keychain status %d", int(status))
	}
	defer C.CFRelease(C.CFTypeRef(message))
	var text [256]C.char
	if C.CFStringGetCString(message, &text[0], C.CFIndex(len(text)), C.kCFStringEncodingUTF8) == 0 {
		return fmt.Errorf("keychain status %d", int(status))
	}
	return fmt.Errorf("keychain status %d: %s", int(status), C.GoString(&text[0]))
}
