package trust

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

type Issuer struct {
	Key          string              `json:"key"`
	Kind         protocol.IssuerKind `json:"kind"`
	Label        string              `json:"label,omitempty"`
	AddedAt      int64               `json:"addedAt"`
	SignedInAt   int64               `json:"signedInAt,omitempty"`
	Acknowledged bool                `json:"acknowledged,omitempty"`
}

func (i Issuer) Name() string {
	switch {
	case i.Label != "":
		return i.Label
	case i.Kind == protocol.IssuerProject:
		return "Paired service"
	default:
		return "Paired device"
	}
}

type AccessRecord struct {
	Account   bool     `json:"account,omitempty"`
	Issuers   []Issuer `json:"issuers"`
	RemovedAt int64    `json:"removedAt,omitempty"`
}

func (r *AccessRecord) UnmarshalJSON(data []byte) error {
	var saved struct {
		Account   bool      `json:"account"`
		Issuers   []Issuer  `json:"issuers"`
		RemovedAt int64     `json:"removedAt"`
		Recovery  *struct{} `json:"recovery"`
		Removals  []struct {
			RemovedAt int64 `json:"removedAt"`
			Seconds   int64 `json:"at"`
		} `json:"removals"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	*r = AccessRecord{
		Account: saved.Account || saved.Recovery != nil, Issuers: saved.Issuers, RemovedAt: saved.RemovedAt,
	}
	for _, removal := range saved.Removals {
		r.RemovedAt = max(r.RemovedAt, removal.RemovedAt, time.Unix(removal.Seconds+1, 0).UnixMilli()-1)
	}
	return nil
}

func (r AccessRecord) indexOf(key string) int {
	return slices.IndexFunc(r.Issuers, func(issuer Issuer) bool { return issuer.Key == key })
}

func (r *AccessRecord) keep(wanted func(Issuer) bool) (changed bool) {
	var kept []Issuer
	for _, issuer := range r.Issuers {
		if wanted(issuer) {
			kept = append(kept, issuer)
		}
	}
	if len(kept) == len(r.Issuers) {
		return false
	}
	r.Issuers = kept
	return true
}

func (r *AccessRecord) change(key string, apply func(*Issuer)) (changed bool) {
	index := r.indexOf(key)
	if index < 0 {
		return false
	}
	r.Issuers = slices.Clone(r.Issuers)
	apply(&r.Issuers[index])
	return true
}
