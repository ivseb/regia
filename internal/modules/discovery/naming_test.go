package discovery

import (
	"context"
	"testing"
	"unicode/utf8"
)

func TestFirstWords(t *testing.T) {
	for in, want := range map[string]string{
		"I clienti chiamano 5.200 volte al mese. Vorrebbero un’app.": "I clienti chiamano 5.200 volte al mese",
		"  Troppe\n foto  da rifare  ":                               "Troppe foto da rifare",
		"Chi decide? Nessuno lo sa":                                  "Chi decide",
		"":                                                           "Nuova Discovery",
		"I clienti che hanno più di una polizza non riescono a vedere tutto insieme sul sito": "I clienti che hanno più di una polizza non riescono a vedere…",
	} {
		if got := firstWords(context.Background(), in); got != want {
			t.Errorf("%q: %q, atteso %q", in, got, want)
		}
	}
	long := firstWords(context.Background(), "parolalunghissimasenzaspazi"+"parolalunghissimasenzaspaziparolalunghissimasenzaspazi")
	if utf8.RuneCountInString(long) > maxFirstWords+1 {
		t.Error(long)
	}
}
