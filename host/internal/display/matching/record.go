package matching

import (
	"errors"
	"io/fs"
	"slices"

	"github.com/lucideproxy/opendesk/host/internal/config"
)

type change struct {
	Screen   Screen  `json:"screen"`
	Scale    float64 `json:"scale"`
	DPI      scaling `json:"dpi,omitzero"`
	Original Mode    `json:"original"`
	Shown    Mode    `json:"shown"`
	Pending  Mode    `json:"pending,omitzero"`
	Saved    Mode    `json:"saved"`
}

type record struct {
	path  string
	known []change
}

func (r *record) load() ([]change, error) {
	err := config.ReadFile(r.path, &r.known)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return r.known, err
}

func (r *record) save(changes []change) error {
	if slices.Equal(changes, r.known) {
		return nil
	}
	var err error
	if len(changes) == 0 {
		err = config.RemoveFile(r.path)
	} else {
		err = config.WriteFile(r.path, changes)
	}
	if err == nil {
		r.known = changes
	}
	return err
}
