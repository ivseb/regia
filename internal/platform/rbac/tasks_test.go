package rbac

import "testing"

// I permessi che non sono lavoro di tutti i giorni: configurazione, macchine (token API) e
// amministrazione. Tutti gli altri devono stare in «Chi fa cosa».
var notDuties = map[string]bool{
	ElementRead: true, CommentWrite: true, AuditRead: true, FinanceRead: true, PortalSubmit: true, RequestOpen: true,
	ProcessAdmin: true, FieldsAdmin: true, RequirementsAdmin: true, TenantAdmin: true,
	ReleaseRead: true, DevsecopsWrite: true, DevsecopsGate: true, GRCCollect: true, AccessImport: true,
	GRCRead: true, PrivacyRead: true, RiskReport: true, ContinuityAdmin: true,
	// Le letture per modulo (reads.go) sono sola lettura, come grc.read e privacy.read.
	RiskRead: true, IncidentRead: true, ProviderRead: true, VulnRead: true,
	// L'ordinamento del backlog lo hanno di partenza tutti i ruoli che modificano gli elementi: il lavoro
	// non si ferma se nessuno lo ha, e «Creare e modificare elementi» è già un'azione coperta.
	BacklogRank: true,
}

func TestDutiesCoverOperationalPermissions(t *testing.T) {
	for _, p := range Known {
		if notDuties[p] {
			continue
		}
		if len(DutiesFor(p)) == 0 {
			t.Errorf("permesso %q: è lavoro di tutti i giorni? aggiungilo a Duties, o a notDuties se non lo è", p)
		}
	}
}

func TestDutiesWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range Duties {
		if seen[d.Key] {
			t.Errorf("azione %q due volte", d.Key)
		}
		seen[d.Key] = true
		if d.Level != DutyBlocking && d.Level != DutyAdvised {
			t.Errorf("azione %q: livello %q", d.Key, d.Level)
		}
		for _, p := range d.Perms {
			if !Assignable(p) {
				t.Errorf("azione %q: permesso %q non assegnabile a un ruolo", d.Key, p)
			}
		}
	}
	// Il release manager o chi configura DevSecOps.
	d := DutiesFor(ReleaseManage)[0]
	if d.Covers(Expand([]string{ArchWrite})) || !d.Covers(Expand([]string{DevsecopsAdmin})) || d.Covers([]string{ElementWrite}) {
		t.Errorf("Covers di %q sbagliato", d.Key)
	}
}
