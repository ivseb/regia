package dashboard

import (
	"slices"
	"testing"
)

func keys(h *Home) []string {
	out := []string{}
	for _, v := range h.Views {
		out = append(out, v.Key)
	}
	return out
}

// Le viste seguono i ruoli anche dopo una personalizzazione: si salvano solo le differenze.
func TestHomeViewsFollowRoles(t *testing.T) {
	all := HomeViews
	h := homeLayout{}.resolve([]string{HomeProjects, HomeRequests}, all)
	if !slices.Equal(keys(h), []string{HomeRequests, HomeProjects}) || !slices.Equal(h.Available, []string{HomeReleases, HomeSecurity}) {
		t.Fatalf("suggested views: %+v", h)
	}
	tiles := []HomeTile{{ID: "requests_phase", Size: "full"}}
	l, err := layoutOf(HomeInput{Views: []HomeView{{Key: HomeSecurity}, {Key: HomeProjects, Tiles: tiles}}}, []string{HomeProjects, HomeRequests}, all)
	if err != nil {
		t.Fatal(err)
	}
	h = l.resolve([]string{HomeProjects, HomeRequests}, all)
	if !slices.Equal(keys(h), []string{HomeSecurity, HomeProjects}) || h.Views[0].Tiles != nil || len(h.Views[1].Tiles) != 1 {
		t.Fatalf("saved views: %+v", h)
	}
	// Un ruolo nuovo porta la sua vista, uno tolto se la riprende.
	if h = l.resolve([]string{HomeReleases}, all); !slices.Equal(keys(h), []string{HomeSecurity, HomeReleases}) {
		t.Fatalf("after a role change: %v", keys(h))
	}
	// Una vista aggiunta sparisce quando mancano i permessi per leggerne i dati.
	if h = l.resolve([]string{HomeProjects}, []string{HomeProjects}); !slices.Equal(keys(h), []string{HomeProjects}) || len(h.Available) != 0 {
		t.Fatalf("without permission: %+v", h)
	}
}

func TestHomeRejectsInvalidChoices(t *testing.T) {
	ok := HomeTile{ID: "chart:0b8f6f5e-3c1d-4a9e-8f1a-2b3c4d5e6f70", Size: "half"}
	if err := checkTiles([]HomeTile{ok}); err != nil {
		t.Fatal(err)
	}
	for _, tiles := range [][]HomeTile{{{ID: "<script>", Size: "half"}}, {{ID: "requests_phase", Size: "huge"}}, {ok, ok}, make([]HomeTile, maxTiles+1)} {
		if checkTiles(tiles) == nil {
			t.Errorf("accepted %+v", tiles)
		}
	}
	for _, views := range [][]HomeView{{{Key: HomeSecurity}}, {{Key: "admin"}}, {{Key: HomeRequests}, {Key: HomeRequests}}} {
		if _, err := layoutOf(HomeInput{Views: views}, nil, []string{HomeRequests}); err == nil {
			t.Errorf("accepted %+v", views)
		}
	}
}
