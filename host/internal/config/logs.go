package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

const maxLogBytes = 5 << 20

type LogFile struct {
	path string
	file *os.File
	size int64
}

func (f Folder) LogPath() (string, error) {
	if runtime.GOOS != "darwin" {
		return filepath.Join(string(f), "host.log"), nil
	}
	home, err := AccountHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Logs", "Dididesk", "host.log"), nil
}

func OpenLog(path string) (*LogFile, error) {
	if err := os.MkdirAll(filepath.Dir(path), privateFolder); err != nil {
		return nil, fmt.Errorf("create the log folder: %w", err)
	}
	log := &LogFile{path: path}
	return log, log.open()
}

func (l *LogFile) Write(data []byte) (int, error) {
	if err := l.open(); err != nil {
		return 0, err
	}
	if l.size > 0 && l.size+int64(len(data)) > maxLogBytes {
		if err := errors.Join(l.rotate(), l.open()); err != nil {
			return 0, err
		}
	}
	written, err := l.file.Write(data)
	l.size += int64(written)
	return written, err
}

func (l *LogFile) Close() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func (l *LogFile) open() error {
	if l.file != nil {
		return nil
	}
	file, err := OpenForAppending(l.path)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		return errors.Join(fmt.Errorf("check the log: %w", err), file.Close())
	}
	l.file, l.size = file, info.Size()
	return nil
}

func (l *LogFile) rotate() error {
	if err := l.Close(); err != nil {
		return fmt.Errorf("close the full log: %w", err)
	}
	if err := os.Rename(l.path, l.path+".old"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("rotate the log: %w", err)
	}
	return nil
}

func OpenForAppending(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, privateFile)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", filepath.Base(path), err)
	}
	return file, nil
}
