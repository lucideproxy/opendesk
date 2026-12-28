package config

import "path/filepath"

func AccountData() (string, error) {
	home, err := AccountHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support"), nil
}
