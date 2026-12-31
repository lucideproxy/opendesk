package linux

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
)

type Store struct{ account string }

func New(account string) *Store { return &Store{account: account} }

func (s *Store) Get(name string) ([]byte, error) {
	path, err := s.path(name)
	if err != nil {
		return nil, err
	}
	data, err := config.ReadBytes(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, keystore.ErrNotFound
	}
	return data, err
}

func (s *Store) Set(name string, data []byte) error {
	path, err := s.path(name)
	if err != nil {
		return err
	}
	return config.WriteBytes(path, data)
}

func (s *Store) Delete(name string) error {
	path, err := s.path(name)
	if err != nil {
		return err
	}
	return config.RemoveFile(path)
}

func (s *Store) path(name string) (string, error) {
	if !filepath.IsLocal(name) || name == "." || filepath.Base(name) != name {
		return "", fmt.Errorf("%q can't name a secret", name)
	}
	if err := os.MkdirAll(s.account, 0o700); err != nil {
		return "", fmt.Errorf("create the user config folder: %w", err)
	}
	if err := checkFolder(s.account, 0o022); err != nil {
		return "", err
	}
	folder := s.account
	for _, component := range []string{"OpenDesk", "Secrets"} {
		folder = filepath.Join(folder, component)
		if err := os.Mkdir(folder, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("create the private folder: %w", err)
		}
		if err := checkFolder(folder, 0o077); err != nil {
			return "", err
		}
	}
	path := filepath.Join(folder, name)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	if err != nil {
		return "", fmt.Errorf("inspect the saved secret: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || !owned(info) || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return "", fmt.Errorf("expected a private file with one link owned by this user at %s", path)
	}
	return path, nil
}

func checkFolder(path string, forbidden fs.FileMode) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect the key store folder: %w", err)
	}
	if !info.IsDir() || !owned(info) || info.Mode().Perm()&forbidden != 0 {
		return fmt.Errorf("unsafe owner, permissions or link at %s", path)
	}
	return nil
}

func owned(info fs.FileInfo) bool { return info.Sys().(*syscall.Stat_t).Uid == uint32(os.Geteuid()) }
