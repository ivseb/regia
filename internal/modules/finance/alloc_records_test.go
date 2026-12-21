package finance

import (
	"encoding/json"
	"strconv"
	"testing"
)

func TestHoursOfMinutes(t *testing.T) {
	// Valori attesi dalla funzione round(minuti / 60.0, 2) del database.
	for m, want := range map[int32]string{1: "0.02", 7: "0.12", 30: "0.5", 90: "1.5", 100: "1.67", 1440: "24"} {
		if got := strconv.FormatFloat(hoursOfMinutes(m), 'f', -1, 64); got != want {
			t.Errorf("%d minuti: %s, atteso %s", m, got, want)
		}
	}
}

func TestAuditPayloadContract(t *testing.T) {
	member := "m1"
	for name, c := range map[string]struct {
		v    any
		want string
	}{
		"rate":    {rateAudit{MemberID: &member, ValidFrom: "2026-01-01"}, `{"member_id":"m1","role_key":null,"valid_from":"2026-01-01","valid_to":null}`},
		"cost":    {costAudit{ElementID: "e", Source: "manual", Kind: "actual", AmountCents: 5, Currency: "EUR", AmountBaseCents: 5}, `{"element_id":"e","source":"manual","kind":"actual","amount_cents":5,"currency":"EUR","amount_base_cents":5}`},
		"overrun": {overrunNotice{Event: "budget_overrun", ElementID: "e", Key: "K-1", Title: "t", ApprovedCents: 1, ExposureCents: 2, OverCents: 1}, `{"event":"budget_overrun","element_id":"e","key":"K-1","title":"t","approved_cents":1,"exposure_cents":2,"over_cents":1}`},
		"node":    {nodeCreateAudit{PeriodID: "p", ParentID: "q", AmountCents: 3}, `{"period_id":"p","parent_id":"q","org_unit_id":null,"element_id":null,"amount_cents":3}`},
	} {
		b, err := json.Marshal(c.v)
		if err != nil || string(b) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", name, b, err, c.want)
		}
	}
}
