package config

import (
	"errors"
	"fmt"
	"os/user"
)

var errNoHome = errors.New("this account has no home folder")

func AccountHome() (string, error) {
	account, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("find the home folder: %w", err)
	}
	if account.HomeDir == "" {
		return "", errNoHome
	}
	return account.HomeDir, nil
}
