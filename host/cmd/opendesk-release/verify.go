package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/lucideproxy/opendesk/host/internal/updates/manifest"
)

func verify(publicPath, directory string, notes *log.Logger) (err error) {
	keys, err := os.OpenRoot(filepath.Dir(publicPath))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, keys.Close()) }()
	encoded, err := keys.ReadFile(filepath.Base(publicPath))
	if err != nil {
		return err
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("invalid Ed25519 public key")
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f, err := root.Open(manifest.FileName)
	if err != nil {
		return err
	}
	signed, err := io.ReadAll(io.LimitReader(f, manifest.MaxSize+1))
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	release, err := manifest.Open(signed, ed25519.PublicKey(key))
	if err != nil {
		return err
	}
	for name, want := range release.Files {
		if !filepath.IsLocal(name) || filepath.Base(name) != name {
			return errors.New("invalid package name")
		}
		got, err := measure(root, name)
		if err != nil {
			return fmt.Errorf("check %s: %w", name, err)
		}
		if got != want {
			return fmt.Errorf("%s does not match the signed release", name)
		}
		notes.Println("verified", name)
	}
	notes.Println("verified OpenDesk", release.Version)
	return nil
}
