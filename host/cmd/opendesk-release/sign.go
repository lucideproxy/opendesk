package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"

	"github.com/lucideproxy/opendesk/host/internal/updates/manifest"
)

var targets = []struct {
	system, architecture string
	optional             bool
}{
	{system: "windows", architecture: "amd64"},
	{system: "darwin", architecture: "arm64"},
	{system: "darwin", architecture: "amd64"},
	{system: "linux", architecture: "arm64", optional: true},
	{system: "linux", architecture: "amd64", optional: true},
}

func sign(keyPath, version, directory string, output io.Writer, notes *log.Logger) (err error) {
	key, err := loadKey(keyPath)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return fmt.Errorf("open the release folder: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	files := make(map[string]manifest.File, len(targets))
	for _, target := range targets {
		name, err := manifest.Name(version, target.system, target.architecture)
		if err != nil {
			return err
		}
		file, err := measure(root, name)
		if target.optional && errors.Is(err, fs.ErrNotExist) {
			notes.Println("skipped", name)
			continue
		}
		if err != nil {
			return fmt.Errorf("measure %s: %w", name, err)
		}
		files[name] = file
		notes.Println("included", name)
	}
	optional := []string{"opendesk-server-" + version + ".zip"}
	for _, arch := range []string{"arm64", "amd64"} {
		base := "OpenDesk-" + version + "-" + arch
		optional = append(optional, base+".dmg", base+"-unsigned.dmg")
	}
	for _, name := range optional {
		file, err := measure(root, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("measure %s: %w", name, err)
		}
		files[name] = file
		notes.Println("included", name)
	}
	signed, err := manifest.Sign(version, files, key)
	if err != nil {
		return err
	}
	public, ok := key.Public().(ed25519.PublicKey)
	if !ok {
		return errors.New("the key has no Ed25519 public key")
	}
	if err := root.WriteFile(manifest.FileName, signed, 0o600); err != nil {
		return fmt.Errorf("save the manifest: %w", err)
	}
	return printKey(public, output)
}

func measure(root *os.Root, name string) (_ manifest.File, err error) {
	info, err := root.Lstat(name)
	if err != nil {
		return manifest.File{}, err
	}
	if !info.Mode().IsRegular() {
		return manifest.File{}, errors.New("it is not a regular file")
	}
	file, err := root.Open(name)
	if err != nil {
		return manifest.File{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(file, manifest.MaxFileSize+1))
	if err != nil {
		return manifest.File{}, err
	}
	return manifest.File{Size: size, SHA256: hex.EncodeToString(digest.Sum(nil))}, nil
}
