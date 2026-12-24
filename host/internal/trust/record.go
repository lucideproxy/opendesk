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
		return "Paired browser"
	}
}

type Removal struct {
	Key       string `json:"key"`
	RemovedAt int64  `json:"removedAt"`
}

func (r *Removal) UnmarshalJSON(data []byte) error {
	var saved struct {
		Key       string `json:"key"`
		RemovedAt int64  `json:"removedAt"`
		Seconds   int64  `json:"at"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	*r = Removal{Key: saved.Key, RemovedAt: saved.RemovedAt}
	if saved.Seconds > 0 {
		r.RemovedAt = time.Unix(saved.Seconds+1, 0).UnixMilli() - 1
	}
	return nil
}

func (r Removal) refuses(issuer Issuer) bool {
	return r.Key == issuer.Key && issuer.SignedInAt <= r.RemovedAt
}

type AccessRecord struct {
	Account  bool      `json:"account,omitempty"`
	Issuers  []Issuer  `json:"issuers"`
	Removals []Removal `json:"removals,omitempty"`
}

func (r *AccessRecord) UnmarshalJSON(data []byte) error {
	var saved struct {
		Account  bool      `json:"account"`
		Issuers  []Issuer  `json:"issuers"`
		Removals []Removal `json:"removals"`
		Recovery *struct{} `json:"recovery"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	*r = AccessRecord{
		Account: saved.Account || saved.Recovery != nil, Issuers: saved.Issuers, Removals: saved.Removals,
	}
	return nil
}

func (r AccessRecord) indexOf(key string) int {
	return slices.IndexFunc(r.Issuers, func(issuer Issuer) bool { return issuer.Key == key })
}

func (r AccessRecord) removalsWithout(key string) []Removal {
	return slices.DeleteFunc(slices.Clone(r.Removals), func(removal Removal) bool { return removal.Key == key })
}
