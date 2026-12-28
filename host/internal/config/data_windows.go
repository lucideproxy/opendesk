package config

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func AccountData() (string, error) {
	folder, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", fmt.Errorf("find the app data folder: %w", err)
	}
	return folder, nil
}
