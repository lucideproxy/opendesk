package pairing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const folderHashLength = 16

var (
	ErrUnpaired = errors.New("this computer is not paired")
	ErrUnsaved  = errors.New("the pairing can't be saved, unlock the key store or allow access")
	ErrKeystore = errors.New("the saved host key can't be read, unlock the key store or allow access")
	ErrDamaged  = errors.New("the saved pairing is damaged, pair this computer again")

	ErrOtherBuild = errors.New("another build of Dididesk saved this pairing, and this one can't open it")

	ErrSuperseded = errors.New("this computer was paired again in the meantime")
)

type Vault struct {
	folder  config.Folder
	secrets keystore.Store
	saving  sync.Mutex
	setting sync.Mutex
}

func NewVault(folder config.Folder, secrets keystore.Store) *Vault {
	return &Vault{folder: folder, secrets: secrets}
}

type record struct {
	MachineID string             `json:"machineId"`
	Server    string             `json:"server"`
	HostSeed  []byte             `json:"hostSeed"`
	Access    trust.AccessRecord `json:"access"`

	PendingServer string `json:"pendingServer,omitempty"`
}

func (r record) isPaired() bool { return r.MachineID != "" && r.Server != "" }

func (r record) isOnlyPending() bool {
	return r.MachineID == "" && r.Server == "" && r.PendingServer != ""
}

func (v *Vault) Load() (*Machine, error) {
	stored, err := v.read()
	if err != nil {
		return nil, err
	}
	settings, err := v.folder.Load()
	if err != nil {
		return nil, err
	}
	return v.open(stored, settings.Name)
}

func (v *Vault) PendingServer() (string, error) {
	stored, err := v.readAny()
	return stored.PendingServer, err
}

func (v *Vault) SetPendingServer(server string) error {
	v.saving.Lock()
	defer v.saving.Unlock()
	stored, err := v.readAny()
	if errors.Is(err, ErrDamaged) {
		stored, err = record{}, nil
	}
	if err != nil || stored.PendingServer == server {
		return err
	}
	stored.PendingServer = server
	return v.write(stored)
}

func (v *Vault) NewCandidate(name string, platform protocol.Platform) (Candidate, error) {
	if _, err := v.read(); err != nil && !errors.Is(err, ErrUnpaired) && !errors.Is(err, ErrDamaged) {
		return Candidate{}, err
	}
	key := trust.NewSigningKey()
	return Candidate{Key: key, HostIdentity: trust.HostIdentity{
		MachineID: trust.RandomID(), HostKey: key.PublicKey(), Name: name, Platform: platform,
	}}, nil
}

func (v *Vault) Adopt(candidate Candidate, server string, issuer trust.Issuer) (machine *Machine, recoveryCode string, err error) {
	next := record{
		MachineID: candidate.MachineID, Server: server, HostSeed: candidate.Key.Seed(),
		Access: trust.AccessRecord{Issuers: []trust.Issuer{issuer}},
	}
	if issuer.Kind == protocol.IssuerDevice {
		secret := trust.NewRecoverySecret()
		keys, err := secret.Derive(candidate.MachineID)
		if err != nil {
			return nil, "", err
		}
		next.Access.Recovery, recoveryCode = new(keys.Access()), secret.Printed()
	}
	if err := v.changeSettings(func(settings *config.State) { settings.Name = candidate.Name }); err != nil {
		return nil, "", err
	}
	v.saving.Lock()
	err = v.write(next)
	v.saving.Unlock()
	if err != nil {
		return nil, "", err
	}
	machine, err = v.open(next, candidate.Name)
	return machine, recoveryCode, err
}

func (v *Vault) Forget() error {
	v.saving.Lock()
	defer v.saving.Unlock()
	if err := v.secrets.Delete(v.recordName()); err != nil && !errors.Is(err, keystore.ErrNotFound) {
		return fmt.Errorf("%w: %w", ErrUnsaved, err)
	}
	return nil
}

func (v *Vault) Reset() error {
	if err := v.Forget(); err != nil {
		return err
	}
	return v.folder.Clear()
}

func (v *Vault) AskOnceAboutStartAtLogin() (first bool, err error) {
	err = v.changeSettings(func(settings *config.State) {
		first, settings.StartAtLoginAsked = !settings.StartAtLoginAsked, true
	})
	return first, err
}

func (v *Vault) VirtualMonitor() (enabled bool, err error) {
	settings, err := v.folder.Load()
	return settings.VirtualMonitor, err
}

func (v *Vault) SetVirtualMonitor(enabled bool) error {
	return v.changeSettings(func(settings *config.State) { settings.VirtualMonitor = enabled })
}

func (v *Vault) changeSettings(change func(*config.State)) error {
	v.setting.Lock()
	defer v.setting.Unlock()
	settings, err := v.folder.Load()
	if err != nil {
		return err
	}
	before := settings
	if change(&settings); settings == before {
		return nil
	}
	return v.folder.Save(settings)
}

func (v *Vault) open(stored record, name string) (*Machine, error) {
	key, err := trust.SigningKeyFromSeed(stored.HostSeed)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	save := func(access trust.AccessRecord) error {
		next := stored
		next.Access = access
		return v.replace(next)
	}
	return &Machine{
		ID: stored.MachineID, Name: name, Server: stored.Server, Key: key,
		Access: trust.NewAccess(stored.Access, save),
	}, nil
}

func (v *Vault) recordName() string {
	digest := sha256.Sum256([]byte(v.folder))
	return "host." + hex.EncodeToString(digest[:])[:folderHashLength]
}

func (v *Vault) read() (record, error) {
	stored, err := v.readAny()
	if err == nil && !stored.isPaired() {
		return record{}, ErrUnpaired
	}
	return stored, err
}

func (v *Vault) readAny() (record, error) {
	data, err := v.secrets.Get(v.recordName())
	switch {
	case errors.Is(err, keystore.ErrNotFound):
		return record{}, nil
	case errors.Is(err, keystore.ErrOtherBuild):
		return record{}, fmt.Errorf("%w: %w", ErrOtherBuild, err)
	case err != nil:
		return record{}, fmt.Errorf("%w: %w", ErrKeystore, err)
	}
	var stored record
	if json.Unmarshal(data, &stored) != nil || !stored.isPaired() && !stored.isOnlyPending() {
		return record{}, ErrDamaged
	}
	return stored, nil
}

func (v *Vault) replace(next record) error {
	v.saving.Lock()
	defer v.saving.Unlock()
	current, err := v.read()
	if err != nil {
		return err
	}
	if current.MachineID != next.MachineID {
		return ErrSuperseded
	}
	next.PendingServer = ""
	if len(next.Access.Issuers) == 0 {
		next.PendingServer = current.PendingServer
	}
	return v.write(next)
}

func (v *Vault) write(next record) error {
	data, err := json.Marshal(next)
	if err != nil {
		return fmt.Errorf("encode the pairing: %w", err)
	}
	if err := v.secrets.Set(v.recordName(), data); err != nil {
		return fmt.Errorf("%w: %w", ErrUnsaved, err)
	}
	return nil
}
