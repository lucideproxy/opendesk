package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/pairing"
	"github.com/lucideproxy/opendesk/host/internal/platform"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

func Pair(ctx context.Context, options Options, system platform.Platform) (err error) {
	if options.Server == "" {
		return ErrNoServer
	}
	vault, release, err := openVault(options.Folder, system)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	pairer := &pairing.Pairer{
		Vault: vault, Server: options.Server, Name: options.Name, Platform: protocol.Platform(system.Name()), Log: options.Log,
		OnCode: func(code string, _ time.Time) {
			logFailure(options.Log, printLine(options.Output, "PAIRING_CODE", code))
		},
		OnProblem: func(problem error) {
			logFailure(options.Log, printLine(options.Output, "PROBLEM", sentence(problem)))
		},
	}
	machine, err := pairer.Run(ctx)
	if err != nil {
		return err
	}
	return printMachine(options.Output, machine)
}

func Status(options Options, system platform.Platform) error {
	running := "no"
	release, err := options.Folder.Lock()
	switch {
	case errors.Is(err, config.ErrRunning):
		running = "yes"
	case err != nil:
		return err
	default:
		if err := release(); err != nil {
			return fmt.Errorf("release the config folder: %w", err)
		}
	}
	if err := printLine(options.Output, "RUNNING", running); err != nil {
		return err
	}
	secrets, err := system.Keystore()
	if err != nil {
		return fmt.Errorf("%w: %w", pairing.ErrKeystore, err)
	}
	machine, err := pairing.NewVault(options.Folder, secrets).Load()
	if errors.Is(err, pairing.ErrUnpaired) {
		return printLine(options.Output, "PAIRED", "no")
	}
	if err != nil {
		return err
	}
	return printMachine(options.Output, machine)
}

func Reset(options Options, system platform.Platform) (err error) {
	vault, release, err := openVault(options.Folder, system)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	if err := vault.Reset(); err != nil {
		return err
	}
	return printLine(options.Output, "PAIRED", "no")
}

func openVault(folder config.Folder, system platform.Platform) (*pairing.Vault, func() error, error) {
	release, err := folder.Lock()
	if err != nil {
		return nil, nil, err
	}
	secrets, err := system.Keystore()
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("%w: %w", pairing.ErrKeystore, err), release())
	}
	return pairing.NewVault(folder, secrets), release, nil
}

func printMachine(output io.Writer, machine *pairing.Machine) error {
	lines := [][2]string{
		{"PAIRED", "yes"}, {"MACHINE_ID", machine.ID}, {"NAME", machine.Name}, {"SERVER", machine.Server},
	}
	for _, issuer := range machine.Access.Issuers() {
		lines = append(lines, [2]string{"ACCESS", fingerprint(issuer) + " " + issuer.Name()})
	}
	for _, line := range lines {
		if err := printLine(output, line[0], line[1]); err != nil {
			return err
		}
	}
	return nil
}

func logFailure(log *slog.Logger, err error) {
	if err != nil {
		log.Error("could not print", "error", err)
	}
}
