package approval

import (
	"reflect"
	"testing"
)

func TestWithoutOffices(t *testing.T) {
	step := func(a Approver) Step { return Step{Approvers: []Approver{a}} }
	sponsor, owner, admin := Approver{Role: "sponsor"}, Approver{Role: "application_owner"}, Approver{Member: "m"}
	cab, pmo := Approver{Body: "cab"}, Approver{Role: "pmo"}
	small := When{AmountLTE: new(int64(100))}
	for name, c := range map[string]struct{ in, want []Rule }{
		"soglie con le stesse firme diventano una regola sola": {
			[]Rule{{When: small, Steps: []Step{step(sponsor)}}, {Steps: []Step{step(sponsor), step(pmo), step(cab)}}},
			[]Rule{{Steps: []Step{step(sponsor)}}}},
		"la regola dell'ufficio cade e resta quella generale": {
			[]Rule{{When: When{If: "rischio: Alto"}, Steps: []Step{step(cab)}}, {Steps: []Step{step(owner)}}},
			[]Rule{{Steps: []Step{step(owner)}}}},
		"se cade l'ultima, la precedente vale per tutti i casi": {
			[]Rule{{When: small, Steps: []Step{}}, {Steps: []Step{step(pmo)}}},
			[]Rule{{Steps: []Step{}}}},
		"senza altre regole decide chi è indicato": {
			[]Rule{{Steps: []Step{step(cab)}}},
			[]Rule{{Steps: []Step{step(admin)}}}},
		"chi firma accanto a un ufficio resta": {
			[]Rule{{Steps: []Step{{Approvers: []Approver{sponsor, cab}}}}},
			[]Rule{{Steps: []Step{step(sponsor)}}}},
	} {
		if got := WithoutOffices(c.in, admin); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, atteso %+v", name, got, c.want)
		}
	}
}
