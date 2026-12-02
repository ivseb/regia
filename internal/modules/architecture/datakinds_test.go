package architecture

import (
	"reflect"
	"testing"
)

// Tipi di dati dell'applicazione (G32): ingresso validato, lettura dei valori di prima, fatti.
func TestDataKinds(t *testing.T) {
	for in, want := range map[string]string{
		"":                        "",
		"personali":               "personali",
		"PII | biometrici":        "personali, particolari",
		"credentials, personal":   "personali, credenziali",
		"finanziari/finanziari":   "finanziari",
		"pubblici":                "nessuno",
		" Giudiziari ; sanitari ": "particolari, giudiziari",
		"aziendali, finanziari":   "finanziari, aziendali",
	} {
		got, err := NormDataKinds(in)
		if err != nil || got != want {
			t.Errorf("NormDataKinds(%q) = %q, %v; atteso %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"Anagrafica clienti", "nessuno, personali", "boh", "aziendali", "personali, aziendali", "nessuno, aziendali"} {
		if _, err := NormDataKinds(bad); err == nil {
			t.Errorf("NormDataKinds(%q): atteso errore", bad)
		}
	}
	for in, want := range map[string]struct {
		kinds  []string
		guided bool
	}{
		"personali, finanziari":  {[]string{"personali", "finanziari"}, true},
		"finanziari, personali":  {[]string{"personali", "finanziari"}, false}, // valido ma non nella forma salvata
		"Anagrafica clienti":     {[]string{"personali"}, false},
		"dati sanitari e PII":    {[]string{"personali", "particolari"}, false},
		"Nessun dato personale":  {[]string{"nessuno"}, false},
		"riservati":              {[]string{}, false},
		"casellario giudiziario": {[]string{"giudiziari"}, false},
	} {
		k, g := ParseDataKinds(in)
		if !reflect.DeepEqual(k, want.kinds) || g != want.guided {
			t.Errorf("ParseDataKinds(%q) = %v, %v; atteso %v, %v", in, k, g, want.kinds, want.guided)
		}
	}
	if !HasPersonalData([]string{"giudiziari"}) || !HasPersonalData([]string{"finanziari"}) || !HasPersonalData([]string{"credenziali"}) {
		t.Error("HasPersonalData: giudiziari, finanziari e credenziali sono personali")
	}
	if HasPersonalData([]string{"finanziari", "credenziali", "aziendali"}) || HasPersonalData([]string{"nessuno"}) {
		t.Error("HasPersonalData: i dati solo aziendali e «nessuno» non sono personali")
	}
	if !HasPersonalData([]string{"personali", "finanziari", "aziendali"}) {
		t.Error("HasPersonalData: «aziendali» non toglie i dati personali dichiarati")
	}
	if got := dataFacts("personali, finanziari", "riservati", "finanziari"); !reflect.DeepEqual(got, []any{"personali", "finanziari", "riservati"}) {
		t.Errorf("dataFacts: %v", got)
	}
}
