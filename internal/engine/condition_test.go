package engine

import "testing"

func TestConditions(t *testing.T) {
	f := Facts{}
	f.Set("estimate_max", 120000.0)
	f.Set("driver", "regulatory", "normativo")
	f.Set("mandatory", true)
	f.Set("state", "Valutazione")
	f.Set("regulatory_deadline", "2026-12-31")
	f.Set("role.sponsor", "Sara Sponsor")
	f.Set("unit", "Area Clienti")

	cases := []struct {
		src  string
		want bool
	}{
		{"", true},
		{"estimate_max: >50000", true},
		{"estimate_max: > 50000", true},
		{"estimate_max: >=120000", true},
		{"estimate_max: <100k", false},
		{"estimate_max: presente", true},
		{"estimate_min: assente", true},
		{"estimate_min: presente", false},
		{"driver: normativo", true},
		{"driver: Strategic, normativo", true},
		{"driver: strategic", false},
		{"-driver: strategic", true},
		{"-driver: strategic, altro", true},
		{"-driver: strategic, normativo", false},
		{"non driver: normativo", false},
		{"mandatory: sì", true},
		{"mandatory: no", false},
		{"state: Valutazione role.sponsor: presente", true},
		{"state: Triage role.sponsor: presente", false},
		{"state: Triage oppure role.sponsor: presente", true},
		{"state: Triage or estimate_max: <10", false},
		{"regulatory_deadline: <2027-01-01", true},
		{"regulatory_deadline: >2027-01-01", false},
		{`unit: "Area Clienti"`, true},
		{`unit: "area clienti", Altro`, true},
		{"estimate_max: 120.000", true},
		{"estimate_max: 120000 e driver: normativo", true},
	}
	for _, c := range cases {
		cond, err := ParseCondition(c.src)
		if err != nil {
			t.Errorf("%q: errore %v", c.src, err)
			continue
		}
		if got := cond.Eval(f); got != c.want {
			t.Errorf("%q = %v, atteso %v", c.src, got, c.want)
		}
	}

	for _, bad := range []string{"estimate_max", "estimate_max:", "oppure state: X", "state: X oppure", `state: "aperta`, "estimate_max: >abc", "non", "state: X Y"} {
		if _, err := ParseCondition(bad); err == nil {
			t.Errorf("%q: atteso un errore", bad)
		}
	}

	if keys := MustCondition("state: A role.sponsor: presente oppure state: B").Keys(); len(keys) != 2 {
		t.Errorf("chiavi: %v", keys)
	}
}
