package testmgmt

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/sqlval"
)

// PlanFilter filtra il piano dei test di uno spazio.
type PlanFilter struct {
	Space  string
	Folder string // id della cartella; "none" = senza cartella; "" = tutte
	Deep   bool   // con le sottocartelle
	Q      string
	Kind   string
	State  string // categoria: todo, in_progress, done, cancelled; "" = tutte tranne le obsolete
	Limit  int
	Offset int
}

// Plan è il piano dei test di uno spazio: cartelle e casi.
type Plan struct {
	Space   SpaceInfo   `json:"space"`
	Folders []Folder    `json:"folders"`
	Items   []CaseBrief `json:"items"`
	Total   int         `json:"total"`
	Can     Can         `json:"can"`
}

// Plan restituisce il piano dei test di uno spazio.
func (s *Service) Plan(ctx context.Context, tx pgx.Tx, actor engine.Actor, f PlanFilter) (*Plan, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if err := requireReady(ctx, tx); err != nil {
		return nil, err
	}
	sp, _, err := s.spaceOf(ctx, tx, actor, f.Space)
	if err != nil {
		return nil, err
	}
	p := &Plan{Space: sp, Items: []CaseBrief{}, Can: can(actor)}
	p.Can.Write = sp.Write
	if p.Folders, err = s.folders(ctx, tx, sp.ID); err != nil {
		return nil, err
	}
	// Casi dello spazio (per «Tutti i casi» e, tolti quelli nelle cartelle, «Senza cartella»).
	q := testsql.New(tx)
	cases, err := q.CountSpaceCases(ctx, testsql.CountSpaceCasesParams{SpaceID: sp.ID, Key: CaseType})
	if err != nil {
		return nil, err
	}
	p.Space.Cases = int(cases)
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 200
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	total, err := q.CountPlanCases(ctx, testsql.CountPlanCasesParams{SpaceID: &sp.ID, CaseType: new(CaseType), Folder: &f.Folder, Deep: &f.Deep,
		Q: new(strings.TrimSpace(f.Q)), Kind: &f.Kind, State: &f.State})
	if err != nil {
		return nil, err
	}
	p.Total = int(total)
	all, err := q.ListPlanCases(ctx, testsql.ListPlanCasesParams{SpaceID: &sp.ID, CaseType: new(CaseType), Folder: &f.Folder, Deep: &f.Deep,
		Q: new(strings.TrimSpace(f.Q)), Kind: &f.Kind, State: &f.State, RowLimit: new(int32(f.Limit)), RowOffset: new(int64(f.Offset))})
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, r := range all {
		x := planCase(r)
		if r.VisibilityLimited {
			ok, err := s.eng.CanRead(ctx, tx, actor, x.ID)
			if err != nil {
				return nil, err
			}
			if !ok {
				p.Total--
				continue
			}
		}
		p.Items = append(p.Items, x)
		ids = append(ids, x.ID)
	}
	last, err := lastOutcomes(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for i := range p.Items {
		if o, ok := last[p.Items[i].ID]; ok {
			p.Items[i].LastOutcome, p.Items[i].LastRunAt = &o.status, o.at
		}
	}
	return p, nil
}

func itoa(n int) string { return strconv.Itoa(n) }

// planCase è la riga del piano come scheda del caso.
func planCase(r testsql.ListPlanCasesRow) CaseBrief {
	c := CaseBrief{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, State: r.State, StateCategory: r.StateCategory,
		Kind: r.Kind, FolderID: r.FolderID, Steps: int(r.Steps), Covers: int(r.Covers)}
	if r.AppID != nil {
		c.Application = &Ref{ID: *r.AppID, Key: sqlval.Deref(r.AppKey), Title: sqlval.Deref(r.AppTitle)}
	}
	return c
}

// outcome è l'ultimo esito di un caso.
type outcome struct {
	status string
	at     *string
}

// lastOutcomes: l'ultimo esito concluso di ogni caso, in qualunque ciclo (nativo o importato).
func lastOutcomes(ctx context.Context, tx pgx.Tx, ids []string) (map[string]outcome, error) {
	out := map[string]outcome{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := testsql.New(tx).LastOutcomes(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		x := r.ExecutedAt.Format(time.RFC3339)
		out[r.TestCaseID] = outcome{status: r.Status, at: &x}
	}
	return out, nil
}

// Coverage sono i casi che verificano un elemento (per un'epic anche quelli delle sue story).
type Coverage struct {
	Element Cover         `json:"element"`
	Cases   []CoveredCase `json:"cases"`
	Summary struct {
		Cases  int `json:"cases"`
		Passed int `json:"passed"`
		Failed int `json:"failed"`
		NotRun int `json:"not_run"`
	} `json:"summary"`
	Can Can `json:"can"`
}

// CoveredCase è un caso nella copertura, con l'elemento che verifica.
type CoveredCase struct {
	CaseBrief
	Via *Cover `json:"via"` // la story figlia, per la copertura di un'epic
}

// CoverageOf restituisce la copertura dei test di un elemento.
func (s *Service) CoverageOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Coverage, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	cv := &Coverage{Element: Cover{ID: el.ID, Key: el.Key, Title: el.Title, Type: el.TypeKey, TypeName: el.TypeName, State: el.State, StateCategory: el.StateCategory},
		Cases: []CoveredCase{}, Can: can(actor)}
	if ok, err := isReady(ctx, tx); err != nil || !ok {
		return cv, err
	}
	// Il caso è collegato all'elemento o a un suo figlio diretto (story di un'epic).
	rows, err := testsql.New(tx).ListCoveredCases(ctx, testsql.ListCoveredCasesParams{ElementID: el.ID, Relation: RelVerifies})
	if err != nil {
		return nil, err
	}
	all := make([]CoveredCase, len(rows))
	for i, r := range rows {
		all[i].CaseBrief = CaseBrief{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, State: r.State, StateCategory: r.StateCategory,
			Kind: r.Kind, FolderID: r.FolderID, Steps: int(r.Steps)}
		if r.ViaID != nil {
			all[i].Via = &Cover{ID: *r.ViaID, Key: sqlval.Deref(r.ViaKey), Title: r.ViaTitle}
		}
	}
	seen := map[string]bool{}
	ids := []string{}
	for _, x := range all {
		if seen[x.ID] {
			continue
		}
		ok, err := s.eng.CanRead(ctx, tx, actor, x.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		seen[x.ID] = true
		cv.Cases = append(cv.Cases, x)
		ids = append(ids, x.ID)
	}
	last, err := lastOutcomes(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for i := range cv.Cases {
		c := &cv.Cases[i]
		if o, ok := last[c.ID]; ok {
			c.LastOutcome, c.LastRunAt = &o.status, o.at
		}
		cv.Summary.Cases++
		switch {
		case c.LastOutcome == nil:
			cv.Summary.NotRun++
		case *c.LastOutcome == "passed":
			cv.Summary.Passed++
		case *c.LastOutcome == "failed" || *c.LastOutcome == "blocked":
			cv.Summary.Failed++
		default:
			cv.Summary.NotRun++
		}
	}
	return cv, nil
}
