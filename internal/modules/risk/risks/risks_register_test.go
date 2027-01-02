package risks

import (
	"slices"
	"testing"

	"regia/internal/modules/risk/config"
)

func TestUsedBandsJoinsTheMatricesInUse(t *testing.T) {
	ms := []*config.Matrix{
		{ID: "a", Bands: []config.Band{{Key: "low", Name: "Basso"}, {Key: "high", Name: "Alto"}}},
		{ID: "b", Bands: []config.Band{{Key: "low", Name: "Basso"}, {Key: "high", Name: "Elevato"}, {Key: "severe", Name: "Grave"}}},
		{ID: "c", Bands: []config.Band{{Key: "unused", Name: "Mai usata"}}},
	}
	for _, c := range []struct {
		name string
		used map[string]bool
		want []string
	}{
		{"both", map[string]bool{"a": true, "b": true}, []string{"low=Basso", "high=Alto / Elevato", "severe=Grave"}},
		{"only the second", map[string]bool{"b": true}, []string{"low=Basso", "high=Elevato", "severe=Grave"}},
		{"no risks yet", map[string]bool{}, []string{"low=Basso", "high=Alto"}},
	} {
		got := []string{}
		for _, b := range usedBands(ms, c.used) {
			got = append(got, b.Key+"="+b.Name)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if ms[0].Bands[1].Name != "Alto" {
		t.Error("joining the names changed the matrix itself")
	}
}
