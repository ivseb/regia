package architecture

import (
	"reflect"
	"testing"
)

// Tipi di dati dell'applicazione: ingresso validato, lettura dei valori di prima, fatti.
func TestDataKinds(t *testing.T) {
	for in, want := range map[string]string{
		"":                        "",
		"personali":               "personal",
		"personal":                "personal",
		"PII | biometrici":        "personal, special",
		"credentials, personal":   "personal, credentials",
		"finanziari/finanziari":   "financial",
		"pubblici":                "none",
		" Giudiziari ; sanitari ": "special, judicial",
		"aziendali, finanziari":   "financial, company_only",
		"company_only, financial": "financial, company_only",
	} {
		got, err := NormDataKinds(in)
		if err != nil || got != want {
			t.Errorf("NormDataKinds(%q) = %q, %v; atteso %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"Anagrafica clienti", "nessuno, personali", "none, personal", "boh", "aziendali", "personali, aziendali", "nessuno, aziendali"} {
		if _, err := NormDataKinds(bad); err == nil {
			t.Errorf("NormDataKinds(%q): atteso errore", bad)
		}
	}
	for in, want := range map[string]struct {
		kinds  []string
		guided bool
	}{
		"personal, financial":    {[]string{"personal", "financial"}, true},
		"personali, finanziari":  {[]string{"personal", "financial"}, false}, // chiavi italiane di prima: valide ma da salvare di nuovo
		"financial, personal":    {[]string{"personal", "financial"}, false}, // valido ma non nella forma salvata
		"Anagrafica clienti":     {[]string{"personal"}, false},
		"dati sanitari e PII":    {[]string{"personal", "special"}, false},
		"Nessun dato personale":  {[]string{"none"}, false},
		"riservati":              {[]string{}, false},
		"casellario giudiziario": {[]string{"judicial"}, false},
	} {
		k, g := ParseDataKinds(in)
		if !reflect.DeepEqual(k, want.kinds) || g != want.guided {
			t.Errorf("ParseDataKinds(%q) = %v, %v; atteso %v, %v", in, k, g, want.kinds, want.guided)
		}
	}
	if !HasPersonalData([]string{DataJudicial}) || !HasPersonalData([]string{DataFinancial}) || !HasPersonalData([]string{DataCredentials}) {
		t.Error("HasPersonalData: giudiziari, finanziari e credenziali sono personali")
	}
	if HasPersonalData([]string{DataFinancial, DataCredentials, DataCompanyOnly}) || HasPersonalData([]string{DataNone}) {
		t.Error("HasPersonalData: i dati solo aziendali e «nessuno» non sono personali")
	}
	if !HasPersonalData([]string{DataPersonal, DataFinancial, DataCompanyOnly}) {
		t.Error("HasPersonalData: «aziendali» non toglie i dati personali dichiarati")
	}
	// Per ogni tipo il codice e la chiave italiana di prima; un testo libero resta com'è.
	if got := dataFacts("personal, financial", "riservati", "finanziari"); !reflect.DeepEqual(got,
		[]any{"personal", "personali", "financial", "finanziari", "riservati"}) {
		t.Errorf("dataFacts: %v", got)
	}
}

// Un valore dell'utente oltre un int4 deve dare errore, non fare il giro e salvare un altro numero.
func TestCheckedInt32Ptr(t *testing.T) {
	big := 4294967296
	if _, err := checkedInt32Ptr(&big); err == nil {
		t.Error("4294967296 doveva essere rifiutato")
	}
	ok := 90
	if p, err := checkedInt32Ptr(&ok); err != nil || p == nil || *p != 90 {
		t.Errorf("90: %v %v", p, err)
	}
	if p, err := checkedInt32Ptr(nil); err != nil || p != nil {
		t.Errorf("nil: %v %v", p, err)
	}
}
