//go:build windows

package windows

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
)

type Store struct{ folder string }

var _ keystore.Store = (*Store)(nil)

func New(folder string) *Store { return &Store{folder: folder} }

func (s *Store) Get(name string) ([]byte, error) {
	path, err := s.path(name)
	if err != nil {
		return nil, err
	}
	sealed, err := config.ReadBytes(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %q: %w", name, keystore.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	value, err := unseal(name, sealed)
	if err != nil {
		return nil, fmt.Errorf("unlock %q: %w", name, err)
	}
	return value, nil
}

func (s *Store) Set(name string, value []byte) error {
	path, err := s.path(name)
	if err != nil {
		return err
	}
	sealed, err := seal(name, value)
	if err != nil {
		return fmt.Errorf("lock %q: %w", name, err)
	}
	return config.WriteBytes(path, sealed)
}

func (s *Store) Delete(name string) error {
	path, err := s.path(name)
	if err != nil {
		return err
	}
	return config.RemoveFile(path)
}

func (s *Store) path(name string) (string, error) {
	if name == "" || name == "." || !filepath.IsLocal(name) || filepath.Base(name) != name {
		return "", fmt.Errorf("%q can't name a secret", name)
	}
	return filepath.Join(s.folder, name), nil
}
