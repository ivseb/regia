package rbac

import (
	"slices"
	"testing"
)

// Ogni permesso assegnabile ha un nome e una descrizione: nel modulo dei ruoli non devono
// comparire chiavi tecniche nude sotto «Altro».
func TestCatalogWithoutBareEntries(t *testing.T) {
	for _, p := range Catalog() {
		if p.Area == "Altro" || p.Name == p.Key || p.Description == "" {
			t.Errorf("permesso %q senza nome o descrizione (area %q)", p.Key, p.Area)
		}
	}
}

// Le implicazioni di compatibilità: nessun ruolo esistente perde poteri.
func TestImplicazioni(t *testing.T) {
	got := Expand([]string{ProcessAdmin, ArchWrite})
	if contains(got, DevsecopsAdmin) {
		t.Fatal("il catalogo non amministra DevSecOps")
	}
	for _, want := range []string{ProcessAdmin, ArchWrite, RequirementsAdmin} {
		if !contains(got, want) {
			t.Errorf("Expand: manca %s in %v", want, got)
		}
	}
	if got := Expand([]string{ElementRead}); len(got) != 1 {
		t.Errorf("Expand non deve aggiungere nulla a element.read: %v", got)
	}
	// Chi gestisce un modulo lo legge; il revisore legge tutti e quattro (reads.go).
	for perm, want := range map[string][]string{
		RiskAdmin: {RiskRead, ProviderRead}, IncidentManage: {IncidentRead}, DevsecopsVuln: {VulnRead},
		DevsecopsAdmin: {VulnRead}, AuditRead: ModuleReads,
	} {
		got := Expand([]string{perm})
		for _, w := range want {
			if !contains(got, w) {
				t.Errorf("Expand(%s): manca %s in %v", perm, w, got)
			}
		}
	}
	if got := Expand([]string{RiskReport}); len(got) != 1 {
		t.Errorf("chi segnala non legge il registro: %v", got)
	}
	if got := Expand([]string{All}); len(got) != 1 || got[0] != All {
		t.Errorf("Expand(*) = %v", got)
	}
}

// La pagina dei ruoli scrive «Chi ha questo permesso <descrizione>»: la descrizione comincia
// con un verbo, quindi con una maiuscola seguita da minuscole (niente sigle in testa).
func TestDescrizioniComincianoConVerbo(t *testing.T) {
	for _, p := range Catalog() {
		r := []rune(p.Description)
		if len(r) < 2 || r[0] < 'A' || r[0] > 'Z' || r[1] < 'a' || r[1] > 'z' {
			t.Errorf("descrizione di %q: deve cominciare con un verbo (%q)", p.Key, p.Description)
		}
	}
}

// Chi modifica gli elementi ordina anche il backlog, finché l'organizzazione non lo toglie: un ruolo di
// sistema nuovo con element.write senza backlog.rank toglierebbe l'ordinamento a chi oggi ce l'ha.
func TestWritersAlsoRankTheBacklog(t *testing.T) {
	for _, roles := range [][]SystemRole{SystemRoles, ImplicitUnitRoles, UnitRoles} {
		for _, r := range roles {
			if slices.Contains(r.Permissions, ElementWrite) && !slices.Contains(r.Permissions, BacklogRank) {
				t.Errorf("il ruolo %s modifica gli elementi ma non ordina il backlog", r.Key)
			}
		}
	}
}
