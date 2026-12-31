package finance

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/finance"
	"regia/internal/modules/finance/importprofile"
)

func marshal(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// I JSON attesi sono quelli prodotti dalle mappe che le struct sostituiscono.
func TestResponseShapesMatchTheOldMaps(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"lista vuota", listOf([]int{}), `{"items":[]}`},
		{"lista nulla", listOf[int](nil), `{"items":null}`},
		{"lista", listOf([]string{"a"}), `{"items":["a"]}`},
		{"albero senza periodo", emptyBudgetTree{Periods: []finance.Period{}, Items: []struct{}{}}, `{"items":[],"periods":[]}`},
		{"modifica senza padre", amountChange{}, `{"node":null,"parent":null}`},
		{"profili", profileList{Items: []importprofile.Profile{}, Fields: map[string]string{"amount": "importo"}}, `{"fields":{"amount":"importo"},"items":[]}`},
	}
	for _, c := range cases {
		var a, b any
		if err := json.Unmarshal([]byte(marshal(t, c.got)), &a); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(c.want), &b); err != nil {
			t.Fatal(err)
		}
		if marshal(t, a) != marshal(t, b) {
			t.Errorf("%s: ottenuto %s, atteso %s", c.name, marshal(t, c.got), c.want)
		}
	}
}

func TestBudgetTreeResponseKeys(t *testing.T) {
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(marshal(t, budgetTreeResponse{PeriodID: "p"})), &got); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"periods", "period_id", "items", "year"} {
		if _, ok := got[k]; !ok {
			t.Errorf("manca la chiave %s", k)
		}
	}
	if len(got) != 4 {
		t.Errorf("chiavi in più: %v", got)
	}
}
