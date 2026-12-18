package engine

import "testing"

func TestConditionPhrase(t *testing.T) {
	names := map[string]string{"production_critical_cves": "CVE critiche in produzione (da correggere, non in eccezione)", "tipo_intervento": "Tipo di intervento"}
	for src, want := range map[string]string{
		"production_critical_cves: 0":                    "CVE critiche in produzione è 0",
		"-tipo_intervento: emergenza":                    "Tipo di intervento non è emergenza",
		"estimate_max: >50000 oppure tipo_intervento: x": "estimate max è più di 50000 oppure Tipo di intervento è x",
		"tipo_intervento: correttivo, evolutivo e a: sì": "Tipo di intervento è correttivo o evolutivo e a è sì",
	} {
		if got := MustCondition(src).Phrase(names); got != want {
			t.Errorf("%q: %q, atteso %q", src, got, want)
		}
	}
}
