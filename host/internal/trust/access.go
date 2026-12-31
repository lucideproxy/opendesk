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
	save   func(AccessRecord) error
	saving sync.Mutex

	lock             sync.RWMutex
	record           AccessRecord
	upcoming         *AccessRecord
	queued           map[*Issuer]struct{}
	revocations      int
	savedRevocations int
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
	save := a.QueueAdd(issuer)
	return save()
}

func (a *Access) QueueAdd(issuer Issuer) func() error {
	a.lock.Lock()
	if a.queued == nil {
		a.queued = make(map[*Issuer]struct{})
	}
	a.queued[&issuer] = struct{}{}
	a.lock.Unlock()
	return func() error {
		return a.replaceWhenSaved(func(next *AccessRecord) (changed bool, err error) {
			if _, ok := a.queued[&issuer]; !ok {
				return false, ErrRemoved
			}
			delete(a.queued, &issuer)
			switch {
			case next.indexOf(issuer.Key) >= 0:
				return false, nil
			case issuer.SignedInAt <= next.RemovedAt:
				return false, ErrRemoved
			case len(next.Issuers) >= maxIssuers:
				return false, ErrTooManyIssuers
			}
			next.Issuers = append(slices.Clone(next.Issuers), issuer)
			return true, nil
		})
	}
}

func (a *Access) Remove(key string, now time.Time) error {
	a.MarkRemoved(key, now)
	return a.SavePending()
}

func (a *Access) Drop(key string) error {
	a.MarkDropped(key)
	return a.SavePending()
}

func (a *Access) KeepOnly(keys []string) error {
	a.MarkUnlisted(keys)
	return a.SavePending()
}

func (a *Access) MarkRemoved(key string, now time.Time) {
	a.revoke(func(issuer Issuer) bool { return issuer.Key != key }, now.UnixMilli())
}

func (a *Access) MarkDropped(key string) {
	a.revoke(func(issuer Issuer) bool { return issuer.Key != key }, 0)
}

func (a *Access) MarkUnlisted(listed []string) {
	a.revoke(func(issuer Issuer) bool { return slices.Contains(listed, issuer.Key) }, 0)
}

func (a *Access) SavePending() error {
	return a.replaceWhenSaved(func(*AccessRecord) (changed bool, err error) {
		return a.revocations != a.savedRevocations, nil
	})
}

func (a *Access) Acknowledge(key string) error {
	return a.replaceWhenSaved(func(next *AccessRecord) (changed bool, err error) {
		return next.change(key, func(issuer *Issuer) { issuer.Acknowledged = true }), nil
	})
}

func (a *Access) NameUnnamed(key, label string) (named bool, err error) {
	err = a.replaceWhenSaved(func(next *AccessRecord) (changed bool, err error) {
		index := next.indexOf(key)
		if index < 0 || label == "" || next.Issuers[index].Label != "" {
			return false, nil
		}
		named = next.change(key, func(issuer *Issuer) { issuer.Label = label })
		return named, nil
	})
	return named && err == nil, err
}

func (a *Access) revoke(keep func(Issuer) bool, removedAt int64) {
	a.lock.Lock()
	defer a.lock.Unlock()
	for issuer := range a.queued {
		if !keep(*issuer) {
			delete(a.queued, issuer)
		}
	}
	change := func(record *AccessRecord) bool {
		return record.keep(func(issuer Issuer) bool {
			if keep(issuer) {
				return true
			}
			if removedAt != 0 {
				record.RemovedAt = max(record.RemovedAt, removedAt, issuer.SignedInAt)
			}
			return false
		})
	}
	changed := change(&a.record)
	if a.upcoming != nil && change(a.upcoming) {
		changed = true
	}
	if changed {
		a.revocations++
	}
}

func (a *Access) replaceWhenSaved(change func(*AccessRecord) (changed bool, err error)) error {
	a.saving.Lock()
	defer a.saving.Unlock()
	next, revocations, changed, err := a.prepare(change)
	if err != nil || !changed {
		return err
	}
	err = a.save(next)
	a.lock.Lock()
	defer a.lock.Unlock()
	if err == nil {
		a.record, a.savedRevocations = *a.upcoming, revocations
	}
	a.upcoming = nil
	return err
}

func (a *Access) prepare(
	change func(*AccessRecord) (changed bool, err error),
) (next AccessRecord, revocations int, changed bool, err error) {
	a.lock.Lock()
	defer a.lock.Unlock()
	next = a.record
	if changed, err = change(&next); err != nil || !changed {
		return AccessRecord{}, 0, false, err
	}
	upcoming := next
	a.upcoming = &upcoming
	return next, a.revocations, true, nil
}
