package trust

import (
	"errors"
	"slices"
	"sync"
	"time"
)

const maxIssuers = 64

var (
	ErrRemoved        = errors.New("this sign-in is older than the last removal on this computer")
	ErrTooManyIssuers = errors.New("too many keys have access already")
)

type Access struct {
	save    func(AccessRecord) error
	lock    sync.RWMutex
	record  AccessRecord
	unsaved bool
}

func NewAccess(record AccessRecord, save func(AccessRecord) error) *Access {
	return &Access{record: record, save: save}
}

func (a *Access) BelongsToAccount() bool {
	a.lock.RLock()
	defer a.lock.RUnlock()
	return a.record.Account
}

func (a *Access) Issuers() []Issuer {
	a.lock.RLock()
	defer a.lock.RUnlock()
	return slices.Clone(a.record.Issuers)
}

func (a *Access) Find(key string) (Issuer, bool) {
	a.lock.RLock()
	defer a.lock.RUnlock()
	index := a.record.indexOf(key)
	if index < 0 {
		return Issuer{}, false
	}
	return a.record.Issuers[index], true
}

func (a *Access) Add(issuer Issuer) error {
	a.lock.Lock()
	defer a.lock.Unlock()
	switch {
	case a.record.indexOf(issuer.Key) >= 0:
		return nil
	case issuer.SignedInAt <= a.record.RemovedAt:
		return ErrRemoved
	case len(a.record.Issuers) >= maxIssuers:
		return ErrTooManyIssuers
	}
	next := a.record
	next.Issuers = append(slices.Clone(a.record.Issuers), issuer)
	return a.replaceWhenSaved(next)
}

func (a *Access) Remove(key string, now time.Time) error {
	a.lock.Lock()
	defer a.lock.Unlock()
	if index := a.record.indexOf(key); index >= 0 {
		a.record.RemovedAt = max(a.record.RemovedAt, now.UnixMilli(), a.record.Issuers[index].SignedInAt)
	}
	return a.keep(func(issuer Issuer) bool { return issuer.Key != key })
}

func (a *Access) Drop(key string) error {
	a.lock.Lock()
	defer a.lock.Unlock()
	return a.keep(func(issuer Issuer) bool { return issuer.Key != key })
}

func (a *Access) KeepOnly(keys []string) error {
	a.lock.Lock()
	defer a.lock.Unlock()
	return a.keep(func(issuer Issuer) bool { return slices.Contains(keys, issuer.Key) })
}

func (a *Access) SavePending() error {
	a.lock.Lock()
	defer a.lock.Unlock()
	return a.savePending()
}

func (a *Access) Acknowledge(key string) error {
	a.lock.Lock()
	defer a.lock.Unlock()
	index := a.record.indexOf(key)
	if index < 0 {
		return nil
	}
	next := a.record
	next.Issuers = slices.Clone(a.record.Issuers)
	next.Issuers[index].Acknowledged = true
	return a.replaceWhenSaved(next)
}

func (a *Access) NameUnnamed(key, label string) (named bool, err error) {
	a.lock.Lock()
	defer a.lock.Unlock()
	index := a.record.indexOf(key)
	if index < 0 || label == "" || a.record.Issuers[index].Label != "" {
		return false, nil
	}
	next := a.record
	next.Issuers = slices.Clone(a.record.Issuers)
	next.Issuers[index].Label = label
	if err := a.replaceWhenSaved(next); err != nil {
		return false, err
	}
	return true, nil
}

func (a *Access) keep(wanted func(Issuer) bool) error {
	var kept []Issuer
	for _, issuer := range a.record.Issuers {
		if wanted(issuer) {
			kept = append(kept, issuer)
		}
	}
	if len(kept) < len(a.record.Issuers) {
		a.record.Issuers, a.unsaved = kept, true
	}
	return a.savePending()
}

func (a *Access) savePending() error {
	if !a.unsaved {
		return nil
	}
	return a.replaceWhenSaved(a.record)
}

func (a *Access) replaceWhenSaved(next AccessRecord) error {
	if err := a.save(next); err != nil {
		return err
	}
	a.record, a.unsaved = next, false
	return nil
}
