package audit

import (
	"slices"
	"strings"
	"testing"
)

// Ogni azione del codice ha un'area per regola (non per ripiego sul tipo di entità), e il filtro
// SQL (che usa PrefissiArea) dà lo stesso risultato di AreaOf: un'azione non può comparire in due aree.
func TestOgniAzioneHaUnArea(t *testing.T) {
	azioni, _ := tutteLeAzioni(t)
	var senza []string
	for a, f := range azioni {
		area := AreaOf(a, "")
		if area == AreaAltro {
			senza = append(senza, a+" ("+f+")")
			continue
		}
		// Il filtro SQL di ogni area sceglie l'azione solo se è dell'area di AreaOf.
		for _, altra := range Aree {
			dentro := slices.ContainsFunc(PrefissiArea(altra), func(p string) bool { return corrisponde(p, a) })
			if dentro != (altra == area) {
				t.Errorf("azione %q: AreaOf dice %s, ma il filtro dell'area %s la %s", a, area, altra, map[bool]string{true: "include", false: "esclude"}[dentro])
			}
		}
	}
	if len(senza) > 0 {
		t.Errorf("azioni senza area: aggiungi il prefisso a prefissiArea in internal/platform/audit/area.go:\n  %s", strings.Join(ordina(senza), "\n  "))
	}
}

func TestAreaOf(t *testing.T) {
	casi := []struct{ azione, entita, area string }{
		{"process.publish", "process", AreaProcessi},
		{"avvio.process.restore", "", AreaProcessi},
		{"avvio.catalog.verify", "", AreaOrganizzazione},
		{"approval.policy.update", "approval_policy", AreaApprovazioni},
		{"tenant.security.update", "tenant", AreaSicurezza},
		{"tenant.modules.update", "tenant", AreaOrganizzazione},
		{"devsecops.gate", "", AreaDevSecOps},
		{"risk_matrix.save", "", AreaRischi},
		{"budget.create", "", AreaFinanza},
		{"element.update", "process", AreaContenuti},
		// Azione sconosciuta: ripiega sul tipo di entità, altrimenti «altro».
		{"qualcosa.di_nuovo", "portal_entry", AreaPortale},
		{"qualcosa.di_nuovo", "boh", AreaAltro},
	}
	for _, c := range casi {
		if got := AreaOf(c.azione, c.entita); got != c.area {
			t.Errorf("AreaOf(%q, %q) = %s, atteso %s", c.azione, c.entita, got, c.area)
		}
	}
	for _, a := range Aree {
		if len(PrefissiArea(a)) == 0 {
			t.Errorf("area %s senza prefissi", a)
		}
	}
}
