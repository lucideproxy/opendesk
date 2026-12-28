package config

import "path/filepath"

func (Folder) logs() (string, error) {
	home, err := AccountHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Logs", "OpenDesk"), nil
}
