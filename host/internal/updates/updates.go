package updates

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/updates/manifest"
)

const checkTimeout = 30 * time.Second

var publicKey string

type Release struct {
	Version string

	name string
	file manifest.File
}

func Enabled() bool { return publicKey != "" }

func Check(ctx context.Context, current string) (Release, error) {
	key, err := pinnedKey()
	if err != nil {
		return Release{}, err
	}
	if err := manifest.CheckVersion(current); err != nil {
		return Release{}, fmt.Errorf("read the installed version: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	var signed bytes.Buffer
	if err := fetch(ctx, manifestURL, manifest.MaxSize, &signed); err != nil {
		return Release{}, fmt.Errorf("check for updates: %w", err)
	}
	latest, err := manifest.Open(signed.Bytes(), key)
	if err != nil {
		return Release{}, err
	}
	newer, err := manifest.Newer(latest.Version, current)
	if err != nil || !newer {
		return Release{}, err
	}
	return pick(latest, runtime.GOOS, runtime.GOARCH)
}

func pick(latest manifest.Manifest, system, architecture string) (Release, error) {
	name, err := manifest.Name(latest.Version, system, architecture)
	if err != nil {
		return Release{}, err
	}
	file, ok := latest.Files[name]
	if !ok {
		return Release{}, fmt.Errorf("OpenDesk %s has no download for %s on %s", latest.Version, system, architecture)
	}
	return Release{Version: latest.Version, name: name, file: file}, nil
}

func pinnedKey() (ed25519.PublicKey, error) {
	if !Enabled() {
		return nil, errors.New("this build does not check for updates")
	}
	key, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("this build has an invalid update key")
	}
	return key, nil
}
