package approval

import "testing"

func TestIndependent(t *testing.T) {
	for _, c := range []struct {
		slots [][]string
		ok    bool
	}{
		{nil, true},
		{[][]string{{}}, false},
		{[][]string{{"u", "v"}, {"u"}}, true},
		{[][]string{{"u", "u"}, {"u"}}, false},
		{[][]string{{"u", "v"}, {"v", "u"}, {"u", "v"}}, false},
		{[][]string{{"u", "v"}, {"v", "w"}, {"u"}}, true},
	} {
		if independent(c.slots) != c.ok {
			t.Errorf("firme %v: atteso %t", c.slots, c.ok)
		}
	}
}

func TestSignatureAlternatives(t *testing.T) {
	a := Destination{Step: 1, Kind: "role", Mode: ModeAny, eligible: []string{"a"}}
	b := Destination{Step: 1, Kind: "member", Mode: ModeAny, eligible: []string{"b"}}
	body := Destination{Step: 1, Kind: "body", Mode: ModeAny, Quorum: 2}
	missing := Destination{Step: 1, Kind: "role", Mode: ModeAny, Gap: true}
	last := Destination{Step: 2, Kind: "role", Mode: ModeAll, eligible: []string{"a"}}
	for _, tc := range []struct {
		ds  []Destination
		gap bool
	}{
		{[]Destination{a, b, last}, false},
		{[]Destination{a, a, last}, true},
		{[]Destination{missing, b, last}, false},
		{[]Destination{missing, a, last}, true},
		{[]Destination{a, body, last}, false},
		{[]Destination{missing}, true},
	} {
		if coverageGap(tc.ds) != tc.gap {
			t.Errorf("passi %v, atteso scoperto=%t", tc.ds, tc.gap)
		}
	}
	a.Mode = ModeAll
	b.Mode = ModeAll
	if !coverageGap([]Destination{a, b, last}) {
		t.Error("tre firme obbligatorie ma solo due candidati")
	}
}
