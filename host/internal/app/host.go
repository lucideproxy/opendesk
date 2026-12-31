package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/app/upkeep"
	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/autostart"
	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/pairing"
	"github.com/lucideproxy/opendesk/host/internal/platform"
	"github.com/lucideproxy/opendesk/host/internal/signaling"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

const (
	commandQueueSize = 16
	storeRetryDelay  = 10 * time.Second
	stopPatience     = 3 * time.Second
	retireLimit      = 5 * time.Second
)

type Host struct {
	options       Options
	system        platform.Platform
	equipment     equipment
	sound         soundSharing
	systemSound   func() (audio.Source, error)
	storeSound    func(*pairing.Vault, bool) error
	board         *board
	commands      chan func(context.Context) error
	startingOver  chan struct{}
	accessChanged chan struct{}
	soundChanged  chan struct{}
	tuneNetwork   func(*webrtc.SettingEngine)

	vault        *pairing.Vault
	server       string
	name         string
	machine      *pairing.Machine
	connection   atomic.Pointer[connection]
	job          *pairingJob
	startAtLogin autostart.Setting
	monitor      *display.Keeper

	updates       updateSource
	upkeep        *upkeep.Keeper
	installations chan installation

	started    bool
	outdated   bool
	blocked    bool
	withApp    bool
	retry      <-chan time.Time
	retryDelay time.Duration

	retiring    sync.WaitGroup
	retireLimit time.Duration
}

func NewHost(options Options, system platform.Platform) *Host {
	h := &Host{
		options: options, system: system, equipment: chooseEquipment(options, system), systemSound: openSystemSound,
		name: options.Name, retryDelay: storeRetryDelay, retireLimit: retireLimit,
		commands: make(chan func(context.Context) error, commandQueueSize), accessChanged: make(chan struct{}, 1),
		startingOver: make(chan struct{}, 1), soundChanged: make(chan struct{}, 1),
		storeSound: (*pairing.Vault).SetSoundSharing,
		updates:    officialUpdates(), installations: make(chan installation),
	}
	h.monitor = display.NewKeeper(display.Config{Fitter: h.equipment.fitter, Log: options.Log, OnProblem: h.showMonitorProblem})
	return h
}

func (h *Host) Run(ctx context.Context) error {
	if err := h.shareRequestedSound(); err != nil {
		return err
	}
	release, err := h.options.Folder.Lock()
	if err != nil {
		return err
	}
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	screen, err := h.openInterface()
	if err != nil {
		return errors.Join(err, release())
	}
	h.board = &board{show: screen.Update}
	h.board.change(func(v *view) { v.machineName, v.version = h.name, h.options.Version })
	h.offerUpdates(quit)
	finished, idle := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(idle)
		err := h.work(ctx)
		if err != nil {
			h.options.Log.Error("the host stopped", "error", err)
			h.board.report(topicStartup, err)
			if h.options.Headless {
				quit()
			}
		}
		finished <- err
	}()
	actions := h.actions(quit)
	actions.Stop = func() {
		quit()
		select {
		case <-idle:
		case <-time.After(stopPatience):
		}
	}
	err = screen.Run(ctx, actions)
	quit()
	return errors.Join(err, <-finished, release())
}

func (h *Host) openInterface() (tray.Tray, error) {
	if h.options.Headless {
		return newConsole(h.options.Output), nil
	}
	opened, err := h.system.Tray()
	if err != nil && h.options.MenuOnly {
		return nil, fmt.Errorf("open the menu: %w", err)
	}
	if err != nil {
		h.options.Log.Warn("there is no tray, printing to the terminal instead", "error", err)
		h.options.Headless = true
		return newConsole(h.options.Output), nil
	}
	return opened, nil
}

func (h *Host) actions(quit func()) tray.Actions {
	command := func(run func(context.Context) error) {
		if !h.queue(run) {
			h.options.Log.Warn("ignored a menu choice because the host is busy")
		}
	}
	always := func(run func()) func(context.Context) error {
		return func(context.Context) error {
			run()
			return nil
		}
	}
	actions := tray.Actions{
		SetServer:         h.setServer,
		StartOver:         h.askToStartOver,
		Pair:              func() { command(h.pairBySigningIn) },
		PairWithApp:       func() { command(h.pairWithApp) },
		Unpair:            func() { command(h.unpair) },
		Disconnect:        h.disconnect,
		RemoveAccess:      h.removeAccess,
		DismissNotice:     func(id string) { command(always(func() { h.dismissNotice(id) })) },
		SetStartAtLogin:   func(enabled bool) { command(always(func() { h.setStartAtLogin(enabled) })) },
		CheckStartAtLogin: func() { command(always(h.checkStartAtLogin)) },
		SetVirtualMonitor: func(enabled bool) { command(always(func() { h.setVirtualMonitor(enabled) })) },
		SetSoundSharing:   h.setSoundSharing,
		SaveSoundSharing:  h.saveSoundAgain,
		Quit:              quit,
	}
	if h.upkeep != nil {
		actions.SetAutomaticUpdates = h.upkeep.SetAutomatic
		actions.CheckForUpdates, actions.InstallUpdate = h.upkeep.Check, h.upkeep.Install
	}
	return actions
}

func (h *Host) queue(run func(context.Context) error) bool {
	select {
	case h.commands <- run:
		return true
	default:
		return false
	}
}

func (h *Host) work(ctx context.Context) error {
	defer h.retiring.Wait()
	defer h.keepMonitor(ctx)()
	defer h.keepUpdated(ctx)()
	defer h.saveBeforeStopping()
	defer h.saveSoundBeforeStopping()
	defer h.disconnectForGood()
	defer h.stopPairing()
	if err := h.startUp(ctx); err != nil && h.options.Headless {
		return err
	}
	for {
		var paired <-chan pairingResult
		if h.job != nil {
			paired = h.job.done
		}
		var ended <-chan error
		if current := h.connection.Load(); current != nil {
			ended = current.ended
		}
		var err error
		select {
		case <-ctx.Done():
			return nil
		case command := <-h.commands:
			err = h.obey(ctx, command)
		case <-h.startingOver:
			err = h.replaceUnreadable(ctx)
		case result := <-paired:
			err = h.finishPairing(result)
		case reason := <-ended:
			err = h.signalingStopped(ctx, reason)
		case <-h.retry:
			h.retry = nil
			err = h.tryAgain(ctx)
		case <-h.accessChanged:
			err = h.reviewAccess(ctx)
		case <-h.soundChanged:
			h.applySoundSharing()
		case asked := <-h.installations:
			asked.done <- h.installUpdate(ctx, asked.path)
		}
		if err != nil && ctx.Err() == nil && h.options.Headless {
			return err
		}
	}
}

func (h *Host) start(ctx context.Context) error {
	h.findStartAtLogin()
	secrets, err := h.system.Keystore()
	if err != nil {
		return fmt.Errorf("%w: %w", pairing.ErrKeystore, err)
	}
	h.vault = pairing.NewVault(h.options.Folder, secrets)
	h.findVirtualMonitor()
	h.findSoundSharing()
	machine, err := h.vault.Load()
	if err != nil && !errors.Is(err, pairing.ErrUnpaired) {
		return err
	}
	if h.server, err = h.chooseServer(machine); err != nil {
		return err
	}
	h.board.change(func(v *view) { v.started, v.canStartOver = true, false })
	h.started = true
	h.board.report(topicStartup, nil)
	if machine == nil {
		h.showServer()
		return h.startPairing(ctx)
	}
	h.serve(machine)
	return h.reviewAccess(ctx)
}

func (h *Host) chooseServer(machine *pairing.Machine) (string, error) {
	if machine == nil {
		pending, err := h.vault.PendingServer()
		if err != nil {
			return "", err
		}
		packaged := ""
		if h.options.Headless {
			packaged = defaultServer
		}
		return firstServer(h.options.Server, pending, packaged)
	}
	server := cmp.Or(h.options.Server, machine.Server)
	if server != machine.Server && !machine.IsAbandoned() {
		return "", ErrOtherServer
	}
	return server, nil
}

func (h *Host) serve(machine *pairing.Machine) {
	h.disconnectForGood()
	h.machine, h.name = machine, cmp.Or(machine.Name, h.name)
	h.showMachine()
	h.showServer()
	h.connect(machine)
	h.options.Log.Info("serving", "machine", machine.ID, "server", machine.Server)
}

func (h *Host) disconnectForGood() {
	current := h.connection.Swap(nil)
	if current == nil {
		return
	}
	current.stop()
	h.board.change(func(v *view) { v.online, v.connected, v.viewerName = false, false, "" })
}

func (h *Host) showMachine() {
	h.board.change(func(v *view) {
		v.machineName, v.paired, v.issuers = h.name, false, nil
		if h.machine != nil {
			v.paired, v.issuers = !h.machine.IsAbandoned(), h.machine.Access.Issuers()
		}
	})
}

func (h *Host) reviewAccess(ctx context.Context) error {
	if h.machine == nil {
		return nil
	}
	if err := h.savePendingAccess(); err != nil {
		h.reportAccess(err)
	}
	h.showMachine()
	if h.machine.IsAbandoned() {
		return h.startOver(ctx, nil)
	}
	return nil
}

func (h *Host) signalingStopped(ctx context.Context, reason error) error {
	if !errors.Is(reason, signaling.ErrRemoved) {
		return nil
	}
	h.options.Log.Warn("the server removed this computer")
	return h.startOver(ctx, reason)
}

func (h *Host) startOver(ctx context.Context, reason error) error {
	h.stopPairing()
	h.disconnectForGood()
	h.machine, h.outdated, h.withApp = nil, true, false
	h.showMachine()
	h.board.change(func(v *view) {
		v.problems[topicSignaling], v.problems[topicAccess] = nil, nil
	})
	err := h.startPairing(ctx)
	if err == nil {
		h.board.report(topicSignaling, reason)
	}
	return err
}

func (h *Host) pairBySigningIn(ctx context.Context) error { return h.pairAgain(ctx, false) }

func (h *Host) pairWithApp(ctx context.Context) error { return h.pairAgain(ctx, true) }

func (h *Host) pairAgain(ctx context.Context, withApp bool) error {
	h.stopPairing()
	if h.machine != nil {
		return nil
	}
	h.withApp = withApp
	return h.startPairing(ctx)
}

func (h *Host) unpair(ctx context.Context) error {
	if h.machine == nil {
		return nil
	}
	h.options.Log.Info("unpairing this computer")
	unpaired := h.machine
	err := h.startOver(ctx, nil)
	h.retire(ctx, unpaired)
	return err
}

func (h *Host) retire(ctx context.Context, unpaired *pairing.Machine) {
	if !unpaired.Access.BelongsToAccount() {
		return
	}
	h.retiring.Go(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), h.retireLimit)
		defer cancel()
		if err := pairing.Retire(ctx, unpaired); err != nil {
			h.options.Log.Warn("the old entry may still be in the dashboard", "error", err)
			return
		}
		h.options.Log.Info("removed the old entry from the account")
	})
}

func (h *Host) disconnect() {
	if current := h.connection.Load(); current != nil {
		current.manager.Disconnect()
	}
}

func (h *Host) removeAccess(id string) {
	if current := h.connection.Load(); current != nil {
		current.manager.RemoveAccess(id)
	}
}

func (h *Host) dismissNotice(id string) {
	if h.machine == nil {
		return
	}
	if issuer, waiting := unacknowledged(h.machine.Access.Issuers()); waiting && issuer.Key == id {
		h.reportAccess(h.machine.Access.Acknowledge(issuer.Key))
		h.showMachine()
	}
}
