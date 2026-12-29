package visibility

import (
	"reflect"
	"testing"
)

func TestRoleCapsHasAndDefaults(t *testing.T) {
	pm := DefaultRoleCaps["project_manager"]
	for _, c := range []string{CapPlans, CapSingle, CapCreatesProject, CapManagesDocuments} {
		if !pm.Has(c) {
			t.Errorf("project_manager deve avere %s", c)
		}
	}
	if pm.Has(CapEditsDemand) || pm.Has("inesistente") {
		t.Error("project_manager non modifica la domanda; una capacità sconosciuta è sempre falsa")
	}
	// I predefiniti riproducono le liste fisse di prima.
	got := rolesWith(DefaultRoleCaps, CapPlans)
	if !reflect.DeepEqual(got, []string{"pmo", "project_manager"}) {
		t.Errorf("plans = %v", got)
	}
	if got := rolesWith(DefaultRoleCaps, CapSingle); !reflect.DeepEqual(got, []string{"business_owner", "program_manager", "project_manager", "sponsor"}) {
		t.Errorf("single = %v", got)
	}
	if got := rolesWith(DefaultRoleCaps, CapCreatesProject); !reflect.DeepEqual(got, []string{"demand_manager", "pmo", "project_manager"}) {
		t.Errorf("creates_project = %v", got)
	}
	if got := rolesWith(DefaultRoleCaps, CapVerifiesEstimate); !reflect.DeepEqual(got, []string{"it_contact"}) {
		t.Errorf("verifies_estimate = %v", got)
	}
	if got := rolesWith(DefaultRoleCaps, CapEditsDemand); !reflect.DeepEqual(got, []string{"demand_manager", "pmo"}) {
		t.Errorf("edits_demand = %v", got)
	}
}

func TestRoleCapsJSON(t *testing.T) {
	if _, declared := ParseRoleCaps([]byte(`{}`)); declared {
		t.Error("«{}» non dichiara niente: vale il ripiego")
	}
	if _, declared := ParseRoleCaps(nil); declared {
		t.Error("vuoto non dichiara niente")
	}
	// Un ruolo a cui si è tolto tutto resta dichiarato (le caselle false sono scritte).
	c, declared := ParseRoleCaps(MarshalRoleCaps(RoleCaps{}))
	if !declared || c.Plans {
		t.Errorf("tutto spento ma dichiarato: %+v %v", c, declared)
	}
	in := RoleCaps{Plans: true, AppointedBy: []string{"body:steering", "team_lead"}, AppointBy: "approvazione"}
	out, declared := ParseRoleCaps(MarshalRoleCaps(in))
	if !declared || !reflect.DeepEqual(in, out) {
		t.Errorf("andata e ritorno: %+v", out)
	}
	if string(DefaultCapsJSON("sconosciuto")) != "{}" {
		t.Error("una chiave sconosciuta nasce senza capacità")
	}
	if c, _ := ParseRoleCaps(DefaultCapsJSON("area_pm")); !reflect.DeepEqual(c.AppointedBy, []string{"team_lead"}) {
		t.Errorf("area_pm: %+v", c)
	}
}
