package reviews

import "testing"

func TestIndipendenzaDellaValutazione(t *testing.T) {
	for _, mode := range []string{"team", "lead"} {
		r := &reviewRow{Deciders: mode}
		actor := perms{team: true, lead: true, conflict: true, independent: true}
		if actor.canDecide(r) {
			t.Fatal("chi compila non firma")
		}
		actor.admin = true
		if !actor.canDecide(r) || actor.ownDecide(r) {
			t.Fatal("eccezione amministrativa")
		}
		other := perms{team: true, lead: true, independent: true}
		if !other.canDecide(r) {
			t.Fatal("gli altri valutatori devono poter decidere")
		}
	}
}
