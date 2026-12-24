package remedy

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// maxPlaces è quanti punti del codice si elencano per riga: gli altri si aprono dall'elenco.
const maxPlaces = 12

// InterventionPlace è un punto da correggere: Expected e Actual dicono, per una configurazione, che cosa ci dovrebbe
// essere e che cosa c'è.
type InterventionPlace struct {
	ID       string `json:"id"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
}

// InterventionExtra è ciò che una riga porta in più secondo il tipo.
type InterventionExtra struct {
	// Validity: per un segreto, se funziona ancora (valid, invalid, unknown).
	Validity string `json:"validity,omitempty"`
	// Test: i segreti stanno solo in file di prova, di solito sono finti.
	Test   bool                `json:"test,omitempty"`
	Places []InterventionPlace `json:"places,omitempty"`
	// Image: l'immagine di base da cambiare; ImageFiles i file che la usano; ImageFixes quanti dei suoi problemi hanno
	// già una correzione.
	Image      string   `json:"image,omitempty"`
	ImageFiles []string `json:"image_files,omitempty"`
	ImageFixes int      `json:"image_fixes,omitempty"`
}

// now dice se la riga viene prima delle altre qualunque sia la scadenza: già usata in attacchi, o un segreto che funziona.
func (it *Intervention) now() bool { return it.KEV || it.Validity == "valid" }

// codeInterventions: segreti, codice, configurazione, licenze. Una riga è un lavoro: la stessa regola in dieci file si
// corregge in una volta. Un segreto ancora valido fa riga da solo.
func (s *Service) codeInterventions(ctx context.Context, tx pgx.Tx, actor engine.Actor, vf vulns.VulnFilter, by map[string]*devboard.BoardService,
	base func(*devboard.BoardService, string, string) Intervention, out *InterventionList) error {
	vf.Category, vf.Stage = "code", "open"
	items, err := s.AllVulns(ctx, tx, actor, vf)
	if err != nil {
		return err
	}
	at := map[string]int{}
	for _, v := range items {
		b := by[sqlval.Deref(v.ServiceID)]
		if b == nil {
			continue
		}
		key := codeGroup(v)
		i, ok := at[key]
		if !ok {
			i = len(out.Items)
			at[key] = i
			it := base(b, InterventionTodo, v.Category)
			it.ID, it.Title, it.Package, it.File, it.Line = key, titleOf(v), v.CVE, v.File, v.Line
			it.Team, it.TeamID, it.InProgress, it.free = v.Team, v.TeamID, true, vulns.VulnTally{}
			it.Validity, it.Test = v.Validity, v.Category == "secret" && v.Test && v.Validity != "valid"
			out.Items = append(out.Items, it)
		}
		out.Items[i].addCode(v)
	}
	return nil
}

func titleOf(v vulns.VulnItem) string {
	if d := sqlval.Deref(v.Description); d != "" {
		return d
	}
	return v.CVE
}

func codeGroup(v vulns.VulnItem) string {
	service := sqlval.Deref(v.ServiceID)
	switch {
	case v.Validity == "valid":
		return v.ID
	case v.Category == "secret" && v.Test:
		return service + "|secret|test"
	}
	return service + "|" + v.Category + "|" + v.CVE
}

func (it *Intervention) addCode(v vulns.VulnItem) {
	it.Count++
	// Più rilievi con parole diverse: vale il nome della regola, che è lo stesso per tutti.
	if it.Title != titleOf(v) {
		it.Title = it.Package
	}
	if it.Package != v.CVE {
		it.Package, it.Title = "", ""
	}
	if vulns.SevRank[v.Severity] > vulns.SevRank[it.MaxSeverity] {
		it.MaxSeverity = v.Severity
	}
	switch v.Severity {
	case "critical":
		it.Critical++
	case "high":
		it.High++
	}
	if v.DueAt != nil && (it.DueAt == nil || v.DueAt.Before(*it.DueAt)) {
		it.DueAt = v.DueAt
	}
	it.Overdue, it.InProgress = it.Overdue || v.Overdue, it.InProgress && v.Stage != "open"
	it.FindingIDs = append(it.FindingIDs, v.ID)
	it.CVEs = addName(it.CVEs, v.CVE)
	it.CVECount = len(it.CVEs)
	if v.AssigneeID == nil {
		it.free[v.ID] = v.Severity
	}
	if v.File != "" && len(it.Places) < maxPlaces {
		it.Places = append(it.Places, InterventionPlace{ID: v.ID, File: v.File, Line: v.Line, Expected: v.Expected, Actual: v.Actual})
	}
}

func addName(list []string, name string) []string {
	for _, x := range list {
		if x == name {
			return list
		}
	}
	return append(list, name)
}
