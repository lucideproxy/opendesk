package updates

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/updates/manifest"
)

const (
	assetHost = "https://release-assets.githubusercontent.com/"
	tagged    = "https://github.com/lucideproxy/opendesk/releases/download/v0.2.0/"
)

type answer struct {
	status   int
	location string
	body     []byte
	unsized  bool
}

type gitHub map[string]answer

func (g gitHub) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := request.Context().Err(); err != nil {
		return nil, err
	}
	found, ok := g[request.URL.String()]
	if !ok {
		found.status = http.StatusNotFound
	}
	response := &http.Response{
		StatusCode: found.status, Header: http.Header{}, Request: request,
		Body: io.NopCloser(bytes.NewReader(found.body)), ContentLength: int64(len(found.body)),
	}
	if found.unsized {
		response.ContentLength = -1
	}
	if found.location != "" {
		response.Header.Set("Location", found.location)
	}
	return response, nil
}

type fixture struct {
	gitHub
	key  ed25519.PrivateKey
	name string
	body []byte
}

func (f fixture) sign(t *testing.T, version string, files map[string]manifest.File) {
	t.Helper()
	signed, err := manifest.Sign(version, files, f.key)
	if err != nil {
		t.Fatal(err)
	}
	f.gitHub[assetHost+"manifest"] = answer{status: http.StatusOK, body: signed}
}

func describe(body []byte) manifest.File {
	digest := sha256.Sum256(body)
	return manifest.File{Size: int64(len(body)), SHA256: hex.EncodeToString(digest[:])}
}

func publish(t *testing.T) fixture {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	name, err := manifest.Name("0.2.0", runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	body := []byte("the new OpenDesk")
	published := fixture{key: private, name: name, body: body, gitHub: gitHub{
		manifestURL:             {status: http.StatusFound, location: tagged + manifest.FileName},
		tagged + "updates.json": {status: http.StatusFound, location: assetHost + "manifest"},
		tagged + name:           {status: http.StatusFound, location: assetHost + "file?sig=1"},
		assetHost + "file?sig=1": {
			status: http.StatusOK, body: body,
		},
	}}
	published.sign(t, "0.2.0", map[string]manifest.File{name: describe(body)})

	previousKey, previousTransport := publicKey, client.Transport
	t.Cleanup(func() { publicKey, client.Transport = previousKey, previousTransport })
	publicKey, client.Transport = base64.StdEncoding.EncodeToString(public), published.gitHub
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	t.Setenv("TMP", temporary)
	t.Setenv("TEMP", temporary)
	return published
}

func check(t *testing.T) Release {
	t.Helper()
	release, err := Check(t.Context(), "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if release.Version != "0.2.0" {
		t.Fatalf("found %q", release.Version)
	}
	return release
}

func expectNothingLeft(t *testing.T) {
	t.Helper()
	left, err := os.ReadDir(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("left %v behind", left)
	}
}

func TestDownloadSavesTheVerifiedFileAlone(t *testing.T) {
	published := publish(t)
	path, err := check(t).Download(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != published.name {
		t.Errorf("saved %s", path)
	}
	if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, published.body) {
		t.Errorf("saved %q, %v", saved, err)
	}
	directory := filepath.Dir(path)
	if files, err := os.ReadDir(directory); err != nil || len(files) != 1 {
		t.Errorf("folder holds %v, %v", files, err)
	}
	if runtime.GOOS != "windows" {
		for name, want := range map[string]os.FileMode{directory: 0o700, path: 0o600} {
			if info, err := os.Stat(name); err != nil || info.Mode().Perm() != want {
				t.Errorf("%s has mode %v, %v", name, info.Mode(), err)
			}
		}
	}
	again, err := check(t).Download(t.Context())
	if err != nil || filepath.Dir(again) == directory {
		t.Errorf("second download went to %s, %v", again, err)
	}
	if err := os.RemoveAll(directory); err != nil {
		t.Error(err)
	}
}

func TestCheckIgnoresVersionsThatAreNotNewer(t *testing.T) {
	publish(t)
	for _, current := range []string{"0.2.0", "0.2.1", "0.10.0", "1.0.0"} {
		if release, err := Check(t.Context(), current); err != nil || release != (Release{}) {
			t.Errorf("%s: %+v, %v", current, release, err)
		}
	}
}

func TestCheckRefusesUnstableInstalledVersions(t *testing.T) {
	publish(t)
	for _, current := range []string{"", "dev", "(devel)", "0.1.0-rc.1", "v0.1.0"} {
		if release, err := Check(t.Context(), current); err == nil {
			t.Errorf("%q: %+v", current, release)
		}
	}
}

func TestCheckNeedsAValidPinnedKey(t *testing.T) {
	publish(t)
	if !Enabled() {
		t.Error("disabled with a key")
	}
	for _, key := range []string{"", "not base64", base64.StdEncoding.EncodeToString([]byte("short"))} {
		publicKey = key
		if Enabled() != (key != "") {
			t.Errorf("Enabled() = %t with %q", Enabled(), key)
		}
		if release, err := Check(t.Context(), "0.1.0"); err == nil {
			t.Errorf("%q: %+v", key, release)
		}
	}
}

func TestCheckRefusesTamperedManifests(t *testing.T) {
	published := publish(t)
	signed := published.gitHub[assetHost+"manifest"].body
	_, stranger, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := manifest.Sign("0.2.0", map[string]manifest.File{published.name: describe(published.body)}, stranger)
	if err != nil {
		t.Fatal(err)
	}
	for name, served := range map[string]answer{
		"other key": {status: http.StatusOK, body: foreign},
		"cut short": {status: http.StatusOK, body: signed[:len(signed)/2]},
		"oversized": {status: http.StatusOK, body: append(bytes.Clone(signed), bytes.Repeat([]byte(" "), manifest.MaxSize)...)},
		"endless": {
			status: http.StatusOK, unsized: true,
			body: append(bytes.Clone(signed), bytes.Repeat([]byte(" "), manifest.MaxSize)...),
		},
		"missing": {status: http.StatusNotFound},
	} {
		published.gitHub[assetHost+"manifest"] = served
		if release, err := Check(t.Context(), "0.1.0"); err == nil {
			t.Errorf("%s: %+v", name, release)
		}
	}
}

func TestCheckRefusesOtherPlatforms(t *testing.T) {
	published := publish(t)
	other, err := manifest.Name("0.2.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if other == published.name {
		other = "OpenDesk-0.2.0-arm64.zip"
	}
	published.sign(t, "0.2.0", map[string]manifest.File{other: describe(published.body)})
	if release, err := Check(t.Context(), "0.1.0"); err == nil {
		t.Errorf("found %+v", release)
	}
	everything := manifest.Manifest{Version: "0.2.0", Files: map[string]manifest.File{published.name: describe(published.body)}}
	if release, err := pick(everything, "freebsd", "amd64"); err == nil {
		t.Errorf("found %+v", release)
	}
}

func TestCheckIgnoresNamesThatAreNotOurs(t *testing.T) {
	published := publish(t)
	file := describe(published.body)
	published.sign(t, "0.2.0", map[string]manifest.File{
		"../" + published.name: file, "https://evil.example/" + published.name: file,
		"OpenDesk-0.1.9-windows-setup.exe": file,
	})
	if release, err := Check(t.Context(), "0.1.0"); err == nil {
		t.Errorf("found %+v", release)
	}
}

func TestDownloadRefusesChangedFiles(t *testing.T) {
	published := publish(t)
	release := check(t)
	flipped := bytes.Clone(published.body)
	flipped[0] ^= 1
	longer := append(bytes.Clone(published.body), '!')
	for name, served := range map[string]answer{
		"changed":        {status: http.StatusOK, body: flipped},
		"shorter":        {status: http.StatusOK, body: published.body[1:]},
		"longer":         {status: http.StatusOK, body: longer},
		"longer unsized": {status: http.StatusOK, body: longer, unsized: true},
		"missing":        {status: http.StatusNotFound},
		"partial":        {status: http.StatusPartialContent, body: published.body},
	} {
		published.gitHub[assetHost+"file?sig=1"] = served
		if path, err := release.Download(t.Context()); err == nil || path != "" {
			t.Errorf("%s: saved %q, %v", name, path, err)
		}
		expectNothingLeft(t)
	}
}

func TestDownloadStopsWhenCancelled(t *testing.T) {
	publish(t)
	release := check(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if path, err := release.Download(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("saved %q, %v", path, err)
	}
	expectNothingLeft(t)
	if path, err := (Release{Version: "0.2.0"}).Download(t.Context()); err == nil {
		t.Errorf("saved %q without a file", path)
	}
}

func TestRedirectsStayOnGitHub(t *testing.T) {
	published := publish(t)
	release := check(t)
	for _, location := range []string{
		"http://release-assets.githubusercontent.com/file",
		"https://user@release-assets.githubusercontent.com/file",
		"https://release-assets.githubusercontent.com:8443/file",
		"https://release-assets.githubusercontent.com.evil.example/file",
		"https://raw.githubusercontent.com/file",
		"https://evil.example/file",
		"https://github.com/someone/opendesk/releases/download/v0.2.0/updates.json",
		"https://github.com/lucideproxy/opendesk/releases/download/v0.2.0/../../../../../someone/updates.json",
		"https://github.com/lucideproxy/opendesk/releases/download/v0.2.0%2F..%2Fupdates.json",
		"https://github.com/login",
	} {
		signed := published.gitHub[assetHost+"manifest"]
		published.gitHub[location] = signed
		published.gitHub[manifestURL] = answer{status: http.StatusFound, location: location}
		if found, err := Check(t.Context(), "0.1.0"); err == nil {
			t.Errorf("%s: %+v", location, found)
		}
		published.gitHub[location] = answer{status: http.StatusOK, body: published.body}
		published.gitHub[tagged+published.name] = answer{status: http.StatusFound, location: location}
		if path, err := release.Download(t.Context()); err == nil {
			t.Errorf("%s: saved %s", location, path)
		}
		expectNothingLeft(t)
	}
	published.gitHub[manifestURL] = answer{status: http.StatusFound, location: assetHost + "loop"}
	published.gitHub[assetHost+"loop"] = answer{status: http.StatusFound, location: assetHost + "loop"}
	if found, err := Check(t.Context(), "0.1.0"); err == nil {
		t.Errorf("followed a loop to %+v", found)
	}
}
