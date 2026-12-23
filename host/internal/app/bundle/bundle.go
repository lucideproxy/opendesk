package bundle

import (
	"path/filepath"
	"strings"
)

const identifier = "dev.dididesk.host"

func isApp(executable, signedAs string) bool {
	return signedAs == identifier || isInsideApp(executable)
}

func isInsideApp(executable string) bool {
	for folder := filepath.Dir(executable); folder != filepath.Dir(folder); folder = filepath.Dir(folder) {
		if strings.EqualFold(filepath.Ext(folder), ".app") {
			return true
		}
	}
	return false
}
