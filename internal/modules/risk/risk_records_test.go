package risk

import (
	"encoding/json"
	"reflect"
	"testing"

	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/providers"
)

// I payload tipizzati devono dare lo stesso JSON delle mappe che hanno sostituito.
func TestRecordsJSONContract(t *testing.T) {
	empty, until := "", "2027-01-31"
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"risk accepted", core.RiskNotice{Event: "risk_accepted", Until: &empty}, `{"event":"risk_accepted","until":""}`},
		{"risk accepted with date", core.RiskNotice{Event: "risk_accepted", Until: &until}, `{"event":"risk_accepted","until":"2027-01-31"}`},
		{"risk rejected", core.RiskNotice{Event: "risk_rejected"}, `{"event":"risk_rejected"}`},
		{"treatment cleared", core.RiskAssessment{Treatment: &empty}, `{"treatment":""}`},
		{"no assessment", core.RiskAssessment{}, `{}`},
		{"matrix without appetite", config.MatrixSaved{Key: "m", Likelihood: 5, Impact: 5, Bands: 4}, `{"key":"m","likelihood":5,"impact":5,"bands":4,"appetite":null}`},
		{"settings", config.SettingsUpdated{Columns: 2, ContractNoticeDays: 90, ReviewNoticeDays: 14}, `{"columns":2,"contract_notice_days":90,"review_notice_days":14,"before":null}`},
		{"contract expiring", providers.ContractExpiring{Event: "contract_expiring", Contract: "C1", Provider: "P", EndDate: ""}, `{"event":"contract_expiring","contract":"C1","provider":"P","end_date":""}`},
		{"import result", config.ImportResult{Matrices: []string{}, Schemes: []string{"dora"}}, `{"matrices":[],"schemes":["dora"],"settings":false,"policy":false}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(c.name, err)
		}
		var a, b any
		if err := json.Unmarshal(got, &a); err != nil {
			t.Fatal(c.name, err)
		}
		if err := json.Unmarshal([]byte(c.want), &b); err != nil {
			t.Fatal(c.name, err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}

func TestRiskChangesFields(t *testing.T) {
	none := ""
	c := core.RiskChanges{Residual: true, ReviewDue: true, Treatment: &none}
	if c.None() || !reflect.DeepEqual(c.Fields(), []string{"residual", "review_due", "treatment"}) {
		t.Fatalf("campi: %v", c.Fields())
	}
	if !(core.RiskChanges{}).None() {
		t.Fatal("senza modifiche")
	}
}

func TestConvertPtr(t *testing.T) {
	if core.ConvertPtr[int, int32](nil) != nil {
		t.Fatal("nil resta nil")
	}
	v := 7
	if p := core.ConvertPtr[int, int32](&v); p == nil || *p != 7 {
		t.Fatal("valore")
	}
}
