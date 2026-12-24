package trust

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

func reload(t *testing.T, record AccessRecord) AccessRecord {
	t.Helper()
	data, err := json.Marshal(record)
	must(t, err)
	var loaded AccessRecord
	must(t, json.Unmarshal(data, &loaded))
	return loaded
}

func TestRecordsSurviveARestart(t *testing.T) {
	for _, record := range []AccessRecord{
		{Issuers: []Issuer{{Key: "project", Kind: protocol.IssuerProject, AddedAt: 5, Acknowledged: true}}},
		{
			Account:   true,
			Issuers:   []Issuer{{Key: "browser", Kind: protocol.IssuerDevice, Label: "Laptop", AddedAt: 5, SignedInAt: 5001}},
			RemovedAt: 6001,
		},
	} {
		if loaded := reload(t, record); !reflect.DeepEqual(loaded, record) {
			t.Errorf("%+v became %+v", record, loaded)
		}
	}
}

func TestRecordsOfThePreviousVersionBelongToAnAccount(t *testing.T) {
	const saved = `{
		"issuers":[{"key":"browser","kind":"device","label":"Laptop","addedAt":5,"enrolledAt":4,"acknowledged":true}],
		"removals":[{"key":"gone","at":7},{"key":"earlier","at":6}],
		"recovery":{"publicKey":"public","macKey":"AAAA"}
	}`
	var loaded AccessRecord
	must(t, json.Unmarshal([]byte(saved), &loaded))
	want := AccessRecord{
		Account:   true,
		Issuers:   []Issuer{{Key: "browser", Kind: protocol.IssuerDevice, Label: "Laptop", AddedAt: 5, Acknowledged: true}},
		RemovedAt: 7999,
	}
	if !reflect.DeepEqual(loaded, want) {
		t.Fatalf("loaded %+v", loaded)
	}
	data, err := json.Marshal(loaded)
	must(t, err)
	if strings.Contains(string(data), "recovery") || !strings.Contains(string(data), `"account":true`) {
		t.Fatalf("saved %s", data)
	}
	var later AccessRecord
	must(t, json.Unmarshal([]byte(`{"account":true,"issuers":[],"removals":[{"key":"gone","removedAt":7001}]}`), &later))
	if later.RemovedAt != 7001 {
		t.Fatalf("forgot a removal: %+v", later)
	}
	var project AccessRecord
	must(t, json.Unmarshal([]byte(`{"issuers":[{"key":"project","kind":"project","addedAt":5}]}`), &project))
	if project.Account {
		t.Fatal("a project's machine belongs to an account")
	}
}
