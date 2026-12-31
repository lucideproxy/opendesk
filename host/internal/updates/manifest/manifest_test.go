package manifest

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"testing"
)

var digest = strings.Repeat("ab", 32)

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return public, private
}

func seal(t *testing.T, key ed25519.PrivateKey, payload string, options *ed25519.Options) []byte {
	t.Helper()
	signature, err := key.Sign(nil, []byte(payload), options)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := json.Marshal(envelope{Payload: []byte(payload), Signature: signature})
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func TestOpenReturnsWhatWasSigned(t *testing.T) {
	public, private := newKey(t)
	want := File{Size: 7, SHA256: digest}
	signed, err := Sign("1.2.3", map[string]File{"a.zip": want}, private)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := Open(signed, public)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Version != "1.2.3" || len(opened.Files) != 1 || opened.Files["a.zip"] != want {
		t.Fatalf("opened %+v", opened)
	}
}

func TestOpenRefusesTampering(t *testing.T) {
	public, private := newKey(t)
	other, _ := newKey(t)
	signed, err := Sign("1.2.3", map[string]File{"a.zip": {Size: 7, SHA256: digest}}, private)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(signed, other); err == nil {
		t.Error("accepted another key's signature")
	}
	change := func(edit func(*envelope)) []byte {
		var outer envelope
		if err := json.Unmarshal(signed, &outer); err != nil {
			t.Fatal(err)
		}
		edit(&outer)
		changed, err := json.Marshal(outer)
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	valid := `{"format":1,"version":"1.2.3","files":{"a.zip":{"size":7,"sha256":"` + digest + `"}}}`
	for name, data := range map[string][]byte{
		"payload": change(func(outer *envelope) {
			outer.Payload = bytes.Replace(outer.Payload, []byte("1.2.3"), []byte("1.2.4"), 1)
		}),
		"signature":         change(func(outer *envelope) { outer.Signature[0] ^= 1 }),
		"missing signature": change(func(outer *envelope) { outer.Signature = nil }),
		"other context":     seal(t, private, valid, &ed25519.Options{}),
		"unsigned":          []byte(valid),
		"trailing data":     append(bytes.Clone(signed), '{'),
		"oversized":         append(bytes.Clone(signed), bytes.Repeat([]byte(" "), MaxSize)...),
		"empty":             nil,
	} {
		if _, err := Open(data, public); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Open(seal(t, private, valid, signing), public); err != nil {
		t.Errorf("refused the untouched manifest: %v", err)
	}
}

func TestOpenRefusesInvalidSignedContent(t *testing.T) {
	public, private := newKey(t)
	file := `{"a.zip":{"size":7,"sha256":"` + digest + `"}}`
	for name, payload := range map[string]string{
		"format":       `{"format":2,"version":"1.2.3","files":` + file + `}`,
		"prerelease":   `{"format":1,"version":"1.2.3-rc.1","files":` + file + `}`,
		"path version": `{"format":1,"version":"../1.2.3","files":` + file + `}`,
		"no files":     `{"format":1,"version":"1.2.3","files":{}}`,
		"empty file":   `{"format":1,"version":"1.2.3","files":{"a.zip":{"size":0,"sha256":"` + digest + `"}}}`,
		"huge file":    `{"format":1,"version":"1.2.3","files":{"a.zip":{"size":536870913,"sha256":"` + digest + `"}}}`,
		"short digest": `{"format":1,"version":"1.2.3","files":{"a.zip":{"size":7,"sha256":"abab"}}}`,
		"not json":     `updates`,
	} {
		if _, err := Open(seal(t, private, payload, signing), public); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestNewerComparesNumbers(t *testing.T) {
	for _, test := range []struct {
		candidate, current string
		want               bool
	}{
		{"0.1.1", "0.1.0", true},
		{"0.10.0", "0.9.9", true},
		{"1.0.0", "0.99.99", true},
		{"0.1.0", "0.1.0", false},
		{"0.9.9", "0.10.0", false},
	} {
		if got, err := Newer(test.candidate, test.current); err != nil || got != test.want {
			t.Errorf("Newer(%s, %s) = %t, %v", test.candidate, test.current, got, err)
		}
	}
}

func TestCheckVersionRefusesAnythingElse(t *testing.T) {
	for _, version := range []string{
		"", "dev", "1", "1.2", "1.2.3.4", "v1.2.3", "01.2.3", "1.2.-3", "1.2.+3", "1.2.3-rc.1", "1.2.3+4",
		"1.2.3 ", "1.2.3/..", "1..3", "1.2.4294967296",
	} {
		if CheckVersion(version) == nil {
			t.Errorf("accepted %q", version)
		}
	}
}

func TestNameCoversEachPlatform(t *testing.T) {
	for _, test := range []struct{ system, architecture, want string }{
		{"windows", "amd64", "OpenDesk-0.1.0-windows-setup.exe"},
		{"windows", "arm64", "OpenDesk-0.1.0-windows-setup.exe"},
		{"darwin", "arm64", "OpenDesk-0.1.0-arm64.zip"},
		{"darwin", "amd64", "OpenDesk-0.1.0-amd64.zip"},
		{"linux", "arm64", "opendesk-host-0.1.0-linux-arm64.tar.gz"},
		{"linux", "amd64", "opendesk-host-0.1.0-linux-amd64.tar.gz"},
	} {
		if got, err := Name("0.1.0", test.system, test.architecture); err != nil || got != test.want {
			t.Errorf("Name(%s, %s) = %q, %v", test.system, test.architecture, got, err)
		}
	}
	for _, test := range [][3]string{
		{"0.1.0", "freebsd", "amd64"}, {"0.1.0", "linux", "386"}, {"../0.1.0", "linux", "amd64"},
	} {
		if name, err := Name(test[0], test[1], test[2]); err == nil {
			t.Errorf("Name(%v) = %q", test, name)
		}
	}
}
