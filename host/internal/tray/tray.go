package tray

import (
	"context"
	"time"
)

type Status int

const (
	StatusUnpaired Status = iota
	StatusOffline
	StatusReady
	StatusConnected
)

type Access struct {
	ID          string
	Name        string
	Fingerprint string
	AddedAt     time.Time
	IsService   bool
}

type UpdateStage int

const (
	UpdateUnknown UpdateStage = iota
	UpdateChecking
	UpdateCurrent
	UpdateAvailable
	UpdateWaiting
	UpdateDownloading
	UpdateInstalling
)

type Update struct {
	ConfirmInstall bool
	Offered        bool
	Automatic      bool
	Stage          UpdateStage
	Version        string
	Problem        string
}

type State struct {
	Status      Status
	MachineName string
	ViewerName  string
	SignInURL   string
	Notice      string
	NoticeID    string
	Problem     string

	Server          string
	NeedsServer     bool
	CanChangeServer bool
	CanStartOver    bool

	PairingWithApp bool
	PairingCode    string
	CodeExpiresAt  time.Time

	Access []Access

	CanStartAtLogin bool
	StartAtLogin    bool

	CanUseVirtualMonitor bool
	VirtualMonitor       bool

	CanShareSound bool
	SoundSharing  bool
	SoundUnsaved  string

	Version string
	Update  Update
}

type Actions struct {
	SetServer         func(address string) error
	StartOver         func()
	Pair              func()
	PairWithApp       func()
	Unpair            func()
	Disconnect        func()
	RemoveAccess      func(id string)
	DismissNotice     func(string)
	SetStartAtLogin   func(enabled bool)
	CheckStartAtLogin func()
	SetVirtualMonitor func(enabled bool)
	SetSoundSharing   func(enabled bool)
	SaveSoundSharing  func()

	SetAutomaticUpdates func(enabled bool)
	CheckForUpdates     func()
	InstallUpdate       func()

	Quit func()
	Stop func()
}

type Tray interface {
	Run(ctx context.Context, actions Actions) error
	Update(state State)
}
