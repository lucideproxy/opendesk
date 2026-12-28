package config

import (
	"fmt"
	"os"
)

func AccountData() (string, error) {
	folder, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the config folder: %w", err)
	}
	return folder, nil
}
