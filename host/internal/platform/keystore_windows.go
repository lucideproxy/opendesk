package platform

import (
	"path/filepath"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
	keystorewindows "github.com/lucideproxy/opendesk/host/internal/keystore/windows"
)

func (native) Keystore() (keystore.Store, error) {
	data, err := config.AccountData()
	if err != nil {
		return nil, err
	}
	return keystorewindows.New(filepath.Join(data, "OpenDesk", "Secrets")), nil
}
