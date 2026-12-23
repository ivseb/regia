package devboard

import (
	"slices"
	"testing"
)

func TestOpenestAddressDecides(t *testing.T) {
	for want, list := range map[string][]Address{
		"internet": {{URL: "https://console", Exposure: "internal"}, {URL: "https://sito", Exposure: "internet"}, {URL: "https://boh"}},
		"internal": {{Exposure: "isolated"}, {Exposure: "internal"}},
		// Un indirizzo di cui non si sa può essere il più aperto: dire «interna» sarebbe una rassicurazione falsa.
		"": {{Exposure: "internal"}, {URL: "https://boh"}},
	} {
		if got := openest(list); got != want {
			t.Errorf("%v: %q, atteso %q", list, got, want)
		}
	}
}

func TestMergeKeepsWhatWasNotAsked(t *testing.T) {
	cur := []Address{{URL: "https://a", Exposure: "internet"}, {URL: "https://b"}}
	url := "https://c"
	got, _ := (&InstallationInput{URL: &url}).merge(cur)
	if !slices.Equal(got, []Address{{URL: "https://c", Exposure: "internet"}, {URL: "https://b"}}) {
		t.Errorf("cambiando l'indirizzo: %v", got)
	}
	got, _ = (&InstallationInput{FillExposure: "internal"}).merge(cur)
	if !slices.Equal(got, []Address{{URL: "https://a", Exposure: "internet"}, {URL: "https://b", Exposure: "internal"}}) {
		t.Errorf("completando: %v", got)
	}
	if cur[1].Exposure != "" {
		t.Error("l'elenco di prima è cambiato")
	}
	if _, changed := (&InstallationInput{}).merge(cur); changed {
		t.Error("senza modifiche non deve cambiare niente")
	}
}
