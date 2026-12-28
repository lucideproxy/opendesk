//go:build unix

package config

import "os"

func replaceFile(draft, path string) error { return os.Rename(draft, path) }
