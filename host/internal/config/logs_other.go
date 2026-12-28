//go:build !darwin

package config

func (f Folder) logs() (string, error) { return string(f), nil }
