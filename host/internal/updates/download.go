package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const downloadTimeout = 30 * time.Minute

func (r Release) Download(ctx context.Context) (path string, err error) {
	if r.name == "" {
		return "", errors.New("there is no update to download")
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	directory, err := os.MkdirTemp("", "opendesk-update-")
	if err != nil {
		return "", fmt.Errorf("make a folder for the update: %w", err)
	}
	if err := r.save(ctx, directory); err != nil {
		return "", errors.Join(fmt.Errorf("download OpenDesk %s: %w", r.Version, err), os.RemoveAll(directory))
	}
	return filepath.Join(directory, r.name), nil
}

func (r Release) save(ctx context.Context, directory string) (err error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	file, err := root.OpenFile(r.name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	digest := sha256.New()
	address := "https://github.com" + downloads + r.Version + "/" + r.name
	err = fetch(ctx, address, r.file.Size, io.MultiWriter(file, digest))
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(digest.Sum(nil)), r.file.SHA256) {
		return errors.New("the file does not match its signed SHA-256")
	}
	return nil
}
