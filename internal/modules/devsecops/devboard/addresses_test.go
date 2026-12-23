package devboard

import (
	"slices"
	"testing"
)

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

func TestWhoSaidItSurvivesOnlyWhereNothingChanged(t *testing.T) {
	before := []Address{{URL: "https://a", Exposure: "internet", From: "pipeline", Said: "pipeline"}, {URL: "https://b", Exposure: "internal", From: "pipeline", Said: "pipeline"}}
	after := []Address{{URL: "https://a", Exposure: "internet", Note: "sito"}, {URL: "https://b", Exposure: "isolated"}, {URL: "https://c", From: "pipeline"}}
	keepSaid(before, after)
	want := []Address{{URL: "https://a", Exposure: "internet", Note: "sito", From: "pipeline", Said: "pipeline"}, {URL: "https://b", Exposure: "isolated", From: "pipeline"}, {URL: "https://c"}}
	if !slices.Equal(after, want) {
		t.Errorf("%+v, atteso %+v", after, want)
	}
}
