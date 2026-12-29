package audit

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Ogni azione scritta nel registro deve avere l'etichetta in italiano e in inglese: il registro
// di audit (web/src/pages/audit/AuditLog.tsx) e il riquadro «Ultime modifiche qui» la mostrano al posto
// del codice. Chi aggiunge un'azione nuova aggiunge la chiave
// `settings.audit.action.<azione>` in un web/src/i18n/{it,en}/settings-*.ts
// (vedi docs/development/config-log.md).

var reKeyLabel = regexp.MustCompile(`"settings\.audit\.action\.([a-z_.0-9]+)"\s*:\s*"([^"]*)"`)

// etichette legge le etichette di una lingua da tutti i file settings*.ts.
func etichette(t *testing.T, root, lingua string) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "web", "src", "i18n", lingua, "settings*.ts"))
	if err != nil || len(files) == 0 {
		t.Fatalf("file del catalogo %s non trovati", lingua)
	}
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range reKeyLabel.FindAllStringSubmatch(string(b), -1) {
			out[m[1]] = m[2]
		}
	}
	return out
}

// dynamicActions: le azioni composte a runtime («"timesheet." + stato»); il codice non le
// scrive per intero, quindi si elencano qui i valori possibili. Chi aggiunge un valore lo
// aggiunge anche qui.
var dynamicActions = []string{
	"defect.comment", "defect.attach", "defect.internal", "defect.analysis", "defect.fixing", "defect.ready", "defect.available", "defect.withdraw", "defect.verified", "defect.reopened", "defect.blocked",
	"discovery.create",
	"discovery.settings",
	"discovery.grant",
	"discovery.remove",
	"discovery.override",
	"discovery.admin_read",
	"discovery.end_override",
	"discovery.archive",
	"discovery.restore",
	"discovery.invite",
	"discovery.revoke",
	"discovery.source",
	"discovery.note",
	"discovery.publish",
	"discovery.transfer",
	"discovery.project",
	"discovery.repository.read",
	"discovery.ai.extract",
	"discovery.ai.ask",
	"discovery.ai.interview",
	"discovery.ai.analysis",
	"discovery.ai.vision",
	"discovery.ai.candidate",
	"sectest.supplier.assign", "sectest.supplier.take", "sectest.supplier.return", "sectest.supplier.approve", "sectest.supplier.revoke",
	"portfolio.value.plan", "portfolio.value.measure", "portfolio.value.decide",
	"devsecops.release_plan.freeze", "devsecops.release_plan.name",
	"timesheet.approved", "timesheet.rejected",
	"grc.evidence.rejected", "grc.evidence.revoked",
	"grc.control.proposal.confirmed", "grc.control.proposal.not_confirmed",
	"exception.draft", "exception.submitted", "exception.approved", "exception.rejected", "exception.expired", "exception.revoked",
	"plan.claim.accepted", "plan.claim.rejected", "plan.deliverable.accepted", "plan.deliverable.rejected",
	"budget.transfer.approved", "budget.transfer.rejected", "budget.alloc_transfer.approved", "budget.alloc_transfer.rejected",
	"page.create", "page.update", "page.restore", "page.publish",
	// devsecops/vulnlife.go («"devsecops.vuln_" + azione») e vulnexc.go («"exception_" + stato»).
	"devsecops.vuln_take", "devsecops.vuln_start", "devsecops.vuln_resolve", "devsecops.vuln_false_positive",
	"devsecops.vuln_reopen", "devsecops.vuln_assign", "devsecops.vuln_exception_revoked", "devsecops.vuln_exception_expired",
	// governance/ratification.go («"governance.ratification." + esito») e testmgmt/acceptance.go («"testing.acceptance." + stato»).
	"governance.ratification.ratified", "governance.ratification.not_ratified",
	"testing.acceptance.signed", "testing.acceptance.rejected", "testing.acceptance.withdrawn",
}

// allActions: quelle scritte nel codice più le dinamiche.
func allActions(t *testing.T) (map[string]string, *scan) {
	t.Helper()
	sc := scanActions(t, repoRoot(t))
	out := map[string]string{}
	for a, f := range sc.azioni {
		out[a] = f
	}
	for _, a := range dynamicActions {
		if _, ok := out[a]; !ok {
			out[a] = "(dinamica)"
		}
	}
	return out, sc
}

func ordina(s []string) []string {
	out := append([]string(nil), s...)
	sort.Strings(out)
	return out
}

func TestEveryActionHasLabel(t *testing.T) {
	root := repoRoot(t)
	azioni, sc := allActions(t)
	if len(azioni) < 200 {
		t.Fatalf("la scansione ha trovato solo %d azioni: il controllo non funziona più", len(azioni))
	}
	for _, lingua := range []string{"it", "en"} {
		et := etichette(t, root, lingua)
		var mancano []string
		for a, f := range azioni {
			if strings.TrimSpace(et[a]) == "" {
				mancano = append(mancano, a+" ("+f+")")
			}
		}
		if len(mancano) > 0 {
			t.Errorf("manca l'etichetta %s per %d azioni; aggiungi «settings.audit.action.<azione>» in web/src/i18n/%s/settings-log-*.ts:\n  %s",
				lingua, len(mancano), lingua, strings.Join(ordina(mancano), "\n  "))
		}
		// Un prefisso composto a runtime («x.» + valore) deve avere almeno una etichetta.
		for p, f := range sc.prefissi {
			trovato := false
			for k := range et {
				if strings.HasPrefix(k, p) {
					trovato = true
					break
				}
			}
			if !trovato {
				t.Errorf("azioni dinamiche «%s…» (%s) senza etichette %s: elenca i valori in azioniDinamiche e scrivi le etichette", p, f, lingua)
			}
		}
	}
	// Le due lingue hanno le stesse chiavi.
	it, en := etichette(t, root, "it"), etichette(t, root, "en")
	for k := range it {
		if _, ok := en[k]; !ok {
			t.Errorf("etichetta %q solo in italiano", k)
		}
	}
	for k := range en {
		if _, ok := it[k]; !ok {
			t.Errorf("etichetta %q solo in inglese", k)
		}
	}
}
