//go:build windows

package windows

import "testing"

func TestOnlyWebAddressesOpen(t *testing.T) {
	for address, want := range map[string]bool{
		"https://desk.example.com/machines": true, "http://localhost:8787/pair": true,
		"https://desk.example.com/pair#ABCDE-FGHJK-MNPQR-STVWX": true,
		"": false, "https://": false, "desk.example.com": false, "file:///C:/Windows/System32/calc.exe": false,
		`C:\Windows\System32\calc.exe`: false, "ms-settings:display": false, "javascript:alert(1)": false,
	} {
		if got := isWebAddress(address); got != want {
			t.Errorf("%q: %t, want %t", address, got, want)
		}
	}
}
