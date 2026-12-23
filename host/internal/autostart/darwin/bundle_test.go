//go:build darwin

package darwin

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const probeVariable = "DIDIDESK_AUTOSTART_PROBE"

const probeInfoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>dev.dididesk.test.autostart</string>
<key>CFBundleExecutable</key><string>probe</string>
<key>CFBundlePackageType</key><string>APPL</string>
</dict></plist>`

func TestMain(m *testing.M) {
	if os.Getenv(probeVariable) == "" {
		os.Exit(m.Run())
	}
	setting, err := New()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	enabled, err := setting.Enabled()
	fmt.Printf("enabled=%v error=%v", enabled, err)
	os.Exit(0)
}

func TestOutsideAnAppBundleItIsUnsupported(t *testing.T) {
	if _, err := New(); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("error %v", err)
	}
}

func TestInsideAnAppBundleTheRealStatusIsReadable(t *testing.T) {
	contents := filepath.Join(t.TempDir(), "Probe.app", "Contents")
	executables := filepath.Join(contents, "MacOS")
	if err := os.MkdirAll(executables, 0o700); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(self, filepath.Join(executables, "probe")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(probeInfoPlist), 0o600); err != nil {
		t.Fatal(err)
	}

	command := exec.CommandContext(t.Context(), "./probe")
	command.Dir = executables
	command.Env = append(os.Environ(), probeVariable+"=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	if !strings.Contains(string(output), "enabled=false error=<nil>") {
		t.Errorf("probe said %q", output)
	}
}
