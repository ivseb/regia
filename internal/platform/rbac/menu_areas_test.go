package rbac

import (
	"slices"
	"testing"
)

func systemMenuRole(t *testing.T, key string) MenuRole {
	t.Helper()
	for _, r := range SystemRoles {
		if r.Key == key {
			return MenuRole{Key: key, Permissions: r.Permissions}
		}
	}
	t.Fatalf("ruolo %s inesistente", key)
	return MenuRole{}
}

func TestMenuAreasOf(t *testing.T) {
	implicit := []MenuRole{{Key: "contributor", Permissions: []string{ElementRead, ElementWrite}}, {Key: "unit_manager", Permissions: []string{ElementWrite}}}
	with := func(keys ...string) []MenuRole {
		out := slices.Clone(implicit)
		for _, k := range keys {
			out = append(out, systemMenuRole(t, k))
		}
		return out
	}
	common := []string{AreaDemand, AreaProjects, AreaDocuments}
	cases := []struct {
		name string
		in   MenuPerson
		want []string
	}{
		{"solo l'appartenenza alla società", MenuPerson{Roles: implicit}, common},
		{"chi tiene i budget non lavora sulla sicurezza", MenuPerson{Roles: with("finance")}, common},
		{"chi scrive richieste non lavora sulle board", MenuPerson{Roles: with("editor")}, common},
		{"in un team o alla guida di un'unità che ne ha", MenuPerson{Roles: with("editor"), Team: true},
			[]string{AreaDemand, AreaProjects, AreaDelivery, AreaTesting, AreaReleases, AreaDevsecops, AreaDocuments, AreaArchitecture}},
		{"tester", MenuPerson{Roles: with("tester")}, []string{AreaDemand, AreaProjects, AreaTesting, AreaDocuments}},
		{"risk manager", MenuPerson{Roles: with("risk_manager")}, []string{AreaDemand, AreaProjects, AreaGRC, AreaDocuments}},
		{"architetto", MenuPerson{Roles: with("architect")}, []string{AreaDemand, AreaProjects, AreaDocuments, AreaArchitecture}},
		{"responsabile di un progetto", MenuPerson{Roles: append(with("editor"), MenuRole{Key: "project_manager", Object: true})},
			[]string{AreaDemand, AreaProjects, AreaDelivery, AreaReleases, AreaDocuments}},
		{"titolare di un rischio", MenuPerson{Roles: implicit, OwnsRisks: true}, []string{AreaDemand, AreaProjects, AreaGRC, AreaDocuments}},
		{"siede nel comitato d'architettura", MenuPerson{Roles: implicit, BodyKinds: []string{"architecture_board"}}, []string{AreaDemand, AreaProjects, AreaDocuments, AreaArchitecture}},
		{"amministra", MenuPerson{Everything: true}, MenuAreas},
	}
	for _, c := range cases {
		if got := MenuAreasOf(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, atteso %v", c.name, got, c.want)
		}
	}
}

// La scelta dell'organizzazione vince sulla proposta, anche per togliere un'area che Regia dà a tutti.
func TestMenuAreasChosenByOrganization(t *testing.T) {
	finance := systemMenuRole(t, "finance")
	finance.Areas = []string{AreaDemand, AreaArchitecture}
	got := MenuAreasOf(MenuPerson{Roles: []MenuRole{{Key: "contributor", Permissions: []string{ElementWrite}}, finance}})
	if want := []string{AreaDemand, AreaArchitecture}; !slices.Equal(got, want) {
		t.Fatalf("%v, atteso %v", got, want)
	}
	// Con un altro ruolo non scelto le aree si sommano.
	got = MenuAreasOf(MenuPerson{Roles: []MenuRole{finance, systemMenuRole(t, "tester")}})
	if !slices.Contains(got, AreaTesting) || !slices.Contains(got, AreaArchitecture) {
		t.Fatalf("aree dei due ruoli: %v", got)
	}
}
