package sendback

import "testing"

// Chi legge la storia trova soltanto ciò che è stato chiesto, con gli importi scritti come nel resto di Regia.
func TestVariationComment(t *testing.T) {
	for want, in := range map[string]DecideInput{
		"Il business chiede 20.000 € in più. Serve il collaudo": {ExtraBudgetCents: 2_000_000, Note: "Serve il collaudo"},
		"Il business chiede un giorno in più.":                  {ExtraDays: 1},
		"Il business chiede 1.500 € in più e 20 giorni in più.": {ExtraBudgetCents: 150_000, ExtraDays: 20},
	} {
		if got := variationComment(in); got != want {
			t.Errorf("%q, atteso %q", got, want)
		}
	}
}
