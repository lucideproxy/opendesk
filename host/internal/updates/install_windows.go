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
	"strings"
	"syscall"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"golang.org/x/sys/windows"
)

func RequiresConfirmation() bool { return false }

func Install(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate OpenDesk: %w", err)
	}
	local, err := config.AccountData()
	if err != nil {
		return err
	}
	if !strings.EqualFold(executable, filepath.Join(local, "Programs", "OpenDesk", "OpenDesk.exe")) {
		return errors.New("open the installed copy of OpenDesk to update")
	}
	cmd, err := updateCommand(path)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start the OpenDesk installer: %w", err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Process.Release(); err != nil {
		slog.Warn("release the OpenDesk installer", "error", err)
	}
	if err := cleanupAfterSetup(path, pid); err != nil {
		slog.Warn("schedule cleanup of the OpenDesk installer", "error", err)
	}
	return nil
}

func updateCommand(path string) (*exec.Cmd, error) {
	name := filepath.Base(path)
	if !filepath.IsAbs(path) || !strings.HasPrefix(name, "OpenDesk-") || !strings.HasSuffix(name, "-windows-setup.exe") {
		return nil, errors.New("unexpected OpenDesk installer name")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("locate the OpenDesk installer: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("the OpenDesk installer must be a regular file")
	}
	return exec.Command(path, "/S", "/UPDATE"), nil
}

const setupCleanup = `
Wait-Process -Id $env:OPENDESK_SETUP_PID -ErrorAction SilentlyContinue
for ($i = 0; $i -lt 20; $i++) {
	try {
		[IO.File]::Delete($env:OPENDESK_SETUP)
		[IO.Directory]::Delete([IO.Path]::GetDirectoryName($env:OPENDESK_SETUP))
		exit 0
	} catch {
		Start-Sleep -Milliseconds 500
	}
}
exit 1`

func cleanupAfterSetup(path string, pid int) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	shell := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Cmd{
		Path:        shell,
		Args:        []string{shell, "-NoProfile", "-NonInteractive", "-Command", setupCleanup},
		Dir:         system,
		Env:         append(os.Environ(), "OPENDESK_SETUP="+path, "OPENDESK_SETUP_PID="+strconv.Itoa(pid)),
		SysProcAttr: &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW},
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
