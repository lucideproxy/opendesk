package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestParseServer(t *testing.T) {
	valid := map[string]string{
		"https://Desk.Example.com":      "https://desk.example.com",
		"https://desk.example.com/":     "https://desk.example.com",
		"https://desk.example.com:443":  "https://desk.example.com",
		"https://desk.example.com:8443": "https://desk.example.com:8443",
		"http://127.0.0.1:80":           "http://127.0.0.1",
		"http://[::1]:8080":             "http://[::1]:8080",
		"http://[::1]":                  "http://[::1]",
		"http://LocalHost:8787":         "http://localhost:8787",
		"https://my_desk.example.com":   "https://my_desk.example.com",
		"https://bücher.example":        "https://xn--bcher-kva.example",
		"https://BÜCHER.example:8443":   "https://xn--bcher-kva.example:8443",
		"https://straße.example":        "https://xn--strae-oqa.example",
	}
	for input, want := range valid {
		if got, err := ParseServer(input); err != nil || got != want {
			t.Errorf("%s became %s, %v", input, got, err)
		}
	}
	for _, input := range []string{
		"", "desk.example.com", "ftp://desk.example.com", "https://", "https://a.example/path",
		"https://user@a.example", "https://a.example?x=1", "https://a.example#x",
		"https://bü cher.example", "https://bü/cher.example",
	} {
		if got, err := ParseServer(input); err == nil {
			t.Errorf("%q was accepted as %s", input, got)
		}
	}
}

func TestPlainHTTPWorksOnlyForThisComputer(t *testing.T) {
	for _, input := range []string{
		"http://desk.example.com", "http://192.168.1.5:8080", "http://0.0.0.0", "http://127.0.0.1.example.com",
		"http://localhost.example.com", "http://[fe80::1]",
	} {
		if got, err := ParseServer(input); !errors.Is(err, ErrInsecureServer) {
			t.Errorf("%s became %q, %v", input, got, err)
		}
	}
}

func TestTypedServersDefaultToHTTPS(t *testing.T) {
	for input, want := range map[string]string{
		" desk.example.com ": "https://desk.example.com", "desk.example.com:8443": "https://desk.example.com:8443",
		"http://127.0.0.1:8787": "http://127.0.0.1:8787", "https://desk.example.com/": "https://desk.example.com",
		"bücher.example": "https://xn--bcher-kva.example",
	} {
		if got, err := ParseTypedServer(input); err != nil || got != want {
			t.Errorf("%q became %q, %v", input, got, err)
		}
	}
	for _, input := range []string{"", "ftp://a.example", "http://a.example", "a.example/path", "a b"} {
		if got, err := ParseTypedServer(input); err == nil {
			t.Errorf("%q was accepted as %s", input, got)
		}
	}
}

func TestStateSurvivesSaveAndClear(t *testing.T) {
	folder := Folder(filepath.Join(t.TempDir(), "nested"))
	if state, err := folder.Load(); err != nil || state != (State{}) {
		t.Fatalf("%+v %v", state, err)
	}
	want := State{Name: "Desk", StartAtLoginAsked: true, VirtualMonitor: true, SoundSharing: true}
	for range 2 {
		if err := folder.Save(want); err != nil {
			t.Fatal(err)
		}
	}
	if state, err := folder.Load(); err != nil || state != want {
		t.Fatalf("%+v %v", state, err)
	}
	entries, err := os.ReadDir(string(folder))
	if err != nil || len(entries) != 1 {
		t.Fatalf("left %v behind, %v", entries, err)
	}
	if info, err := entries[0].Info(); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("state is readable by others: %v %v", info.Mode(), err)
	}
	if err := folder.Clear(); err != nil {
		t.Fatal(err)
	}
	if state, err := folder.Load(); err != nil || state != (State{}) {
		t.Fatalf("%+v %v", state, err)
	}
}

func TestAnExplicitVirtualMonitorChoiceBeatsTheDefault(t *testing.T) {
	folder := Folder(t.TempDir())
	expect := func(want map[bool]bool) {
		t.Helper()
		state, err := folder.Load()
		if err != nil {
			t.Fatal(err)
		}
		for byDefault, enabled := range want {
			if state.UsesVirtualMonitor(byDefault) != enabled {
				t.Errorf("%+v with default %v isn't %v", state, byDefault, enabled)
			}
		}
	}
	expect(map[bool]bool{true: true, false: false})
	for _, chosen := range []bool{false, true, false} {
		state := State{Name: "Desk"}
		state.ChooseVirtualMonitor(chosen)
		if err := folder.Save(state); err != nil {
			t.Fatal(err)
		}
		expect(map[bool]bool{true: chosen, false: chosen})
	}
	if err := os.WriteFile(folder.statePath(), []byte(`{"name":"Desk","virtualMonitor":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	expect(map[bool]bool{true: true, false: true})
}

func TestDamagedStateIsAnError(t *testing.T) {
	folder := Folder(t.TempDir())
	if err := os.WriteFile(folder.statePath(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := folder.Load(); err == nil {
		t.Fatal("damaged state was treated as empty")
	}
}

func TestOnlyOneHostHoldsTheFolder(t *testing.T) {
	folder := Folder(filepath.Join(t.TempDir(), "nested"))
	release, err := folder.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := folder.Lock(); !errors.Is(err, ErrRunning) {
		t.Fatalf("a second lock returned %v", err)
	}
	if other, err := Folder(t.TempDir()).Lock(); err != nil {
		t.Fatalf("another folder is locked too: %v", err)
	} else if err := other(); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	again, err := folder.Lock()
	if err != nil {
		t.Fatalf("the lock was not released: %v", err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
	}
}

func TestLogsRotateAndStayPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "host.log")
	write := func(size int) {
		t.Helper()
		file, err := OpenLog(path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = file.Write(make([]byte, size))
		if err := errors.Join(err, file.Close()); err != nil {
			t.Fatal(err)
		}
	}
	write(maxLogBytes)
	write(1)
	write(2)
	for name, want := range map[string]int64{path: 3, path + ".old": maxLogBytes} {
		info, err := os.Stat(name)
		if err != nil || info.Size() != want || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %+v, %v", name, info, err)
		}
	}
}

func TestAnOpenLogCannotFillTheDisk(t *testing.T) {
	folder := t.TempDir()
	log, err := OpenLog(filepath.Join(folder, "host.log"))
	if err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 100_000)
	for range 4 * maxLogBytes / len(line) {
		if _, err := log.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		total += info.Size()
	}
	if len(entries) != 2 || total > 2*maxLogBytes {
		t.Fatalf("%d files hold %d bytes", len(entries), total)
	}
}
