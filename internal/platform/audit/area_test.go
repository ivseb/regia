package audit

import (
	"slices"
	"strings"
	"testing"
)

// Ogni azione del codice ha un'area per regola (non per ripiego sul tipo di entità), e il filtro
// SQL (che usa PrefissiArea) dà lo stesso risultato di AreaOf: un'azione non può comparire in due aree.
func TestEveryActionHasArea(t *testing.T) {
	azioni, _ := allActions(t)
	var senza []string
	for a, f := range azioni {
		area := AreaOf(a, "")
		if area == AreaOther {
			senza = append(senza, a+" ("+f+")")
			continue
		}
		// Il filtro SQL di ogni area sceglie l'azione solo se è dell'area di AreaOf.
		for _, altra := range Aree {
			inside := slices.ContainsFunc(PrefissiArea(altra), func(p string) bool { return matches(p, a) })
			if inside != (altra == area) {
				t.Errorf("azione %q: AreaOf dice %s, ma il filtro dell'area %s la %s", a, area, altra, map[bool]string{true: "include", false: "esclude"}[inside])
			}
		}
	}
	if len(senza) > 0 {
		t.Errorf("azioni senza area: aggiungi il prefisso a prefissiArea in internal/platform/audit/area.go:\n  %s", strings.Join(ordina(senza), "\n  "))
	}
}

func TestAreaOf(t *testing.T) {
	casi := []struct{ azione, entity, area string }{
		{"process.publish", "process", AreaProcesses},
		{"setup.process.restore", "", AreaProcesses},
		{"setup.catalog.verify", "", AreaOrganizzazione},
		// Righe scritte prima dei codici inglesi: restano nella loro area.
		{"avvio.step.guida", "", AreaOrganizzazione},
		{"pianodoc.recalc", "", AreaProjects},
		{"azione_pronta.norma", "", AreaGRC},
		{"approval.policy.update", "approval_policy", AreaApprovals},
		{"tenant.security.update", "tenant", AreaSecurity},
		{"tenant.modules.update", "tenant", AreaOrganizzazione},
		{"devsecops.gate", "", AreaDevSecOps},
		{"risk_matrix.save", "", AreaRisks},
		{"budget.create", "", AreaFinance},
		// I punteggi delle richieste servono alla classifica del portafoglio, non sono valutazioni.
		{"scorecard.score", "", AreaProjects},
		{"scorecard.publish", "", AreaProjects},
		{"questionnaire.publish", "", AreaAssessments},
		{"element.update", "process", AreaContents},
		// Azione sconosciuta: ripiega sul tipo di entità, altrimenti «altro».
		{"qualcosa.di_nuovo", "portal_entry", AreaPortal},
		{"qualcosa.di_nuovo", "boh", AreaOther},
	}
	for _, c := range casi {
		if got := AreaOf(c.azione, c.entity); got != c.area {
			t.Errorf("AreaOf(%q, %q) = %s, atteso %s", c.azione, c.entity, got, c.area)
		}
	}
	for _, a := range Aree {
		if len(PrefissiArea(a)) == 0 {
			t.Errorf("area %s senza prefissi", a)
		}
	}
}
