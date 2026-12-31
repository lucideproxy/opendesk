package updates

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func extractBundle(ctx context.Context, path, stage string) error {
	if !filepath.IsAbs(path) {
		return errors.New("the OpenDesk archive needs an absolute path")
	}
	if err := checkArchive(path); err != nil {
		return fmt.Errorf("check the OpenDesk archive: %w", err)
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/ditto", "-x", "-k", "--qtn")
	cmd.Args = append(cmd.Args, path, stage)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("unpack OpenDesk.app: %w: %s", errors.Join(ctx.Err(), err), strings.TrimSpace(string(output)))
	}
	return nil
}

func checkArchive(path string) (err error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	remaining := uint64(512 << 20)
	for _, file := range reader.File {
		name := strings.TrimSuffix(file.Name, "/")
		if !strings.HasPrefix(file.Name, appName+"/") || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") ||
			(!file.Mode().IsRegular() && !file.Mode().IsDir()) || file.UncompressedSize64 > remaining {
			return fmt.Errorf("unexpected archive entry %q", file.Name)
		}
		remaining -= file.UncompressedSize64
	}
	return nil
}

var teamID = regexp.MustCompile(`^[A-Z0-9]{10}$`)

func runningTeam(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/codesign", "--display", "--verbose=2")
	cmd.Args = append(cmd.Args, "+"+strconv.Itoa(os.Getpid()))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("read the running app signature: %w", errors.Join(ctx.Err(), err))
	}
	return signingTeam(string(output))
}

func signingTeam(details string) (string, error) {
	var team string
	var adhoc bool
	for line := range strings.Lines(details) {
		line = strings.TrimSuffix(line, "\n")
		if value, ok := strings.CutPrefix(line, "TeamIdentifier="); ok {
			team = value
		}
		adhoc = adhoc || line == "Signature=adhoc"
	}
	if teamID.MatchString(team) {
		return team, nil
	}
	if team == "not set" && adhoc {
		return "", nil
	}
	return "", errors.New("cannot identify the OpenDesk signing team")
}

func verifyBundle(ctx context.Context, app, team string) error {
	if err := unix.Access(filepath.Join(app, appExecutable), unix.X_OK); err != nil {
		return fmt.Errorf("cannot run the OpenDesk executable: %w", err)
	}
	requirement := `identifier "dev.opendesk.host" and info[CFBundleIdentifier] = "dev.opendesk.host" and info[CFBundleExecutable] = "opendesk-host"`
	if team != "" {
		requirement += ` and anchor apple generic and certificate leaf[subject.OU] = "` + team + `"`
	}
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x86_64"
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", "--deep", "--all-architectures")
	cmd.Args = append(cmd.Args, "--architecture", arch, "-R="+requirement, app)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("verify the OpenDesk signature and identity: %w: %s", errors.Join(ctx.Err(), err), strings.TrimSpace(string(output)))
	}
	return nil
}
