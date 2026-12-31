package updates

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func makeTestApp(t *testing.T, marker, identifier string) string {
	t.Helper()
	app := filepath.Join(t.TempDir(), "Mac's $HOME & (Apps)", appName)
	for _, folder := range []string{"Contents/MacOS", "Contents/Resources"} {
		if err := os.MkdirAll(filepath.Join(app, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	plist, err := os.ReadFile("../../packaging/macos/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	info := strings.ReplaceAll(string(plist), "@VERSION@", "1.2.3")
	info = strings.ReplaceAll(info, "dev.opendesk.host", identifier)
	root, err := os.OpenRoot(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(
		root.WriteFile("Contents/Info.plist", []byte(info), 0o600),
		root.WriteFile("Contents/Resources/marker", []byte(marker), 0o600),
		root.Close(),
	); err != nil {
		t.Fatal(err)
	}
	copyCommand := exec.CommandContext(t.Context(), "/bin/cp", "/usr/bin/true")
	copyCommand.Args = append(copyCommand.Args, filepath.Join(app, appExecutable))
	if output, err := copyCommand.CombinedOutput(); err != nil {
		t.Fatalf("copy: %v: %s", err, output)
	}
	sign := exec.CommandContext(t.Context(), "/usr/bin/codesign", "--force", "--options", "runtime", "--sign", "-")
	sign.Args = append(sign.Args, app)
	if output, err := sign.CombinedOutput(); err != nil {
		t.Fatalf("sign: %v: %s", err, output)
	}
	return app
}

func testArchive(t *testing.T, app string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "OpenDesk-1.2.3-arm64.zip")
	cmd := exec.CommandContext(t.Context(), "/usr/bin/ditto", "-c", "-k", "--keepParent")
	cmd.Args = append(cmd.Args, app, path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("archive: %v: %s", err, output)
	}
	return path
}

func expectApp(t *testing.T, app, marker string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(app, "Contents/Resources/marker"))
	if err != nil || string(got) != marker {
		t.Fatalf("expected %s at %s, got %q: %v", marker, app, got, err)
	}
}

func TestInstallBundleExchangesAppsAndCleansTheDownload(t *testing.T) {
	installed := makeTestApp(t, "old", "dev.opendesk.host")
	path := testArchive(t, makeTestApp(t, "new", "dev.opendesk.host"))
	var backup string
	err := installBundle(t.Context(), path, installed, "", func(app, stage string) error {
		if app != installed || filepath.Dir(stage) != filepath.Dir(installed) {
			t.Fatalf("unexpected relaunch: %q %q", app, stage)
		}
		backup = filepath.Join(stage, appName)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	expectApp(t, installed, "new")
	expectApp(t, backup, "old")
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("download folder remains: %v", err)
	}
}

func TestFailedRelaunchRestoresTheOriginalBundle(t *testing.T) {
	installed := makeTestApp(t, "old", "dev.opendesk.host")
	path := testArchive(t, makeTestApp(t, "new", "dev.opendesk.host"))
	failure := errors.New("cannot launch")
	err := installBundle(t.Context(), path, installed, "", func(app, stage string) error {
		expectApp(t, app, "new")
		expectApp(t, filepath.Join(stage, appName), "old")
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("expected relaunch failure, got %v", err)
	}
	expectFailedUpdate(t, installed, path)
}

func TestRelaunchAfterExit(t *testing.T) {
	for _, launcher := range []string{"/usr/bin/true", "/usr/bin/false"} {
		t.Run(filepath.Base(launcher), func(t *testing.T) {
			app := makeTestApp(t, "new", "dev.opendesk.host")
			backup := makeTestApp(t, "old", "dev.opendesk.host")
			stage := filepath.Dir(backup)
			parent := exec.CommandContext(t.Context(), "/bin/sh", "-c", `/bin/sleep 0.1 && [ -d "$1" ]`, "test-parent")
			parent.Args = append(parent.Args, stage)
			if err := parent.Start(); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", relaunchScript, "opendesk-relaunch")
			cmd.Args = append(cmd.Args, strconv.Itoa(parent.Process.Pid), app, stage, launcher)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if err := parent.Wait(); err != nil {
				t.Fatal(err)
			}
			err := cmd.Wait()
			if launcher == "/usr/bin/true" {
				if err != nil {
					t.Fatal(err)
				}
				expectApp(t, app, "new")
			} else {
				if err == nil {
					t.Fatal("expected a failed launch")
				}
				expectApp(t, app, "old")
			}
			if _, err := os.Stat(stage); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("staging folder remains: %v", err)
			}
		})
	}
}

func expectFailedUpdate(t *testing.T, installed, path string) {
	t.Helper()
	expectApp(t, installed, "old")
	files, err := os.ReadDir(filepath.Dir(installed))
	if err != nil || len(files) != 1 {
		t.Fatalf("staging was not cleaned: %v, %v", files, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("download must remain for caller on failure: %v", err)
	}
}

func TestRefuseInvalidBundlesBeforeSwapping(t *testing.T) {
	installed := makeTestApp(t, "old", "dev.opendesk.host")
	for _, test := range []string{"wrong identity", "tampered", "not executable"} {
		t.Run(test, func(t *testing.T) {
			identifier := "dev.opendesk.host"
			if test == "wrong identity" {
				identifier = "dev.opendesk.other"
			}
			app := makeTestApp(t, "new", identifier)
			switch test {
			case "tampered":
				if err := os.WriteFile(filepath.Join(app, "Contents/Resources/marker"), []byte("oops"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "not executable":
				if err := os.Chmod(filepath.Join(app, appExecutable), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			path := testArchive(t, app)
			err := installBundle(t.Context(), path, installed, "", func(string, string) error {
				t.Fatal("relaunch attempted")
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), "check the updated app") {
				t.Fatalf("expected rejection of staged app, got %v", err)
			}
			expectFailedUpdate(t, installed, path)
		})
	}
}

func TestPreserveSigningTeam(t *testing.T) {
	if team, err := signingTeam("Signature=adhoc\nTeamIdentifier=not set\n"); err != nil || team != "" {
		t.Fatalf("ad-hoc preview: %q, %v", team, err)
	}
	for _, details := range []string{"", "TeamIdentifier=not set", "TeamIdentifier=ABC1234567 or true"} {
		if _, err := signingTeam(details); err == nil {
			t.Fatalf("accepted %q", details)
		}
	}
	team, err := signingTeam("TeamIdentifier=ABC1234567\n")
	if err != nil || team != "ABC1234567" {
		t.Fatalf("team: %q, %v", team, err)
	}
	if err := verifyBundle(t.Context(), makeTestApp(t, "new", "dev.opendesk.host"), team); err == nil {
		t.Fatal("ad-hoc preview accepted for a signed app")
	}
}

func TestInstallOnlyInApplications(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"Downloads", "Volumes/OpenDesk", "Applications"} {
		app := filepath.Join(home, folder, appName)
		exe := filepath.Join(app, appExecutable)
		if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		installed, err := installedApp(exe, home)
		if folder == "Applications" {
			if err != nil || installed != app {
				t.Fatalf("installed %s: %v", installed, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "Applications") {
			t.Fatalf("expected installation instructions for %s: %v", folder, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Install(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled update: %v", err)
	}
}

func TestRefuseArchiveEscapes(t *testing.T) {
	for _, entry := range []string{"../outside", "OpenDesk.app/../../outside", "Other.app/data", "OpenDesk.app/link"} {
		path := filepath.Join(t.TempDir(), "bad.zip")
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		archive := zip.NewWriter(file)
		header := zip.FileHeader{Name: entry}
		if strings.HasSuffix(entry, "/link") {
			header.SetMode(os.ModeSymlink | 0o600)
		}
		_, err = archive.CreateHeader(&header)
		if err := errors.Join(err, archive.Close(), file.Close()); err != nil {
			t.Fatal(err)
		}
		if err := checkArchive(path); err == nil {
			t.Errorf("accepted %s", entry)
		}
	}
}
