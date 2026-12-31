package updates

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"golang.org/x/sys/unix"
)

const (
	appName       = "OpenDesk.app"
	appExecutable = "Contents/MacOS/opendesk-host"
)

func RequiresConfirmation() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	team, err := runningTeam(ctx)
	return err != nil || team == ""
}

func Install(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate OpenDesk: %w", err)
	}
	home, err := config.AccountHome()
	if err != nil {
		return err
	}
	installed, err := installedApp(executable, home)
	if err != nil {
		return err
	}
	team, err := runningTeam(ctx)
	if err != nil {
		return err
	}
	return installBundle(ctx, path, installed, team, startRelaunch)
}

func installedApp(executable, home string) (string, error) {
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", fmt.Errorf("locate OpenDesk: %w", err)
	}
	for _, applications := range []string{"/Applications", filepath.Join(home, "Applications")} {
		app := filepath.Join(applications, appName)
		if resolved == filepath.Join(app, appExecutable) {
			return app, nil
		}
	}
	return "", errors.New("move OpenDesk.app from the disk image or downloads to Applications or ~/Applications and open it there to update")
}

func installBundle(ctx context.Context, path, installed, team string, launch func(string, string) error) (err error) {
	if err := verifyBundle(ctx, installed, team); err != nil {
		return fmt.Errorf("check the installed app: %w", err)
	}
	stage, err := os.MkdirTemp(filepath.Dir(installed), ".OpenDesk-update-*")
	if err != nil {
		return fmt.Errorf("cannot write to Applications, move OpenDesk.app to ~/Applications to update: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			err = errors.Join(err, os.RemoveAll(stage))
		}
	}()
	if err := extractBundle(ctx, path, stage); err != nil {
		return err
	}
	staged := filepath.Join(stage, appName)
	if err := verifyBundle(ctx, staged, team); err != nil {
		return fmt.Errorf("check the updated app: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := unix.RenamexNp(installed, staged, unix.RENAME_SWAP); err != nil {
		return fmt.Errorf("cannot replace OpenDesk.app, check your access to Applications: %w", err)
	}
	if err := launch(installed, stage); err != nil {
		if restore := unix.RenamexNp(installed, staged, unix.RENAME_SWAP); restore != nil {
			cleanup = false
			return errors.Join(err, fmt.Errorf("restore OpenDesk.app from %s: %w", staged, restore))
		}
		return err
	}
	cleanup = false
	if err := errors.Join(os.Remove(path), os.Remove(filepath.Dir(path))); err != nil {
		slog.Warn("clean up the downloaded update", "error", err)
	}
	return nil
}

const relaunchScript = `
parent=$1
app=$2
stage=$3
launch=$4
while kill -0 "$parent" 2>/dev/null; do /bin/sleep 0.2; done
for attempt in 1 2 3; do
	if "$launch" "$app"; then
		/bin/rm -rf "$stage"
		exit 0
	fi
	/bin/sleep 0.5
done
[ -d "$stage/OpenDesk.app" ] || exit 1
/bin/mv "$app" "$stage/failed.app" || exit 1
if /bin/mv "$stage/OpenDesk.app" "$app"; then
	/bin/rm -rf "$stage"
	"$launch" "$app"
else
	/bin/mv "$stage/failed.app" "$app"
	exit 1
fi
`

func startRelaunch(installed, stage string) error {
	cmd := exec.Command("/bin/sh", "-c", relaunchScript, "opendesk-relaunch")
	cmd.Args = append(cmd.Args, strconv.Itoa(os.Getpid()), installed, stage, "/usr/bin/open")
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("schedule the OpenDesk relaunch: %w", err)
	}
	if err := cmd.Process.Release(); err != nil {
		slog.Warn("release the OpenDesk relaunch process", "error", err)
	}
	return nil
}
