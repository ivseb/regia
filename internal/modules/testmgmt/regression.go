package testmgmt

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/clip"
	"regia/internal/platform/sqlval"
)

// Regressione per rischio (docs/development/test-management.md «Regressione per rischio»): per un
// ciclo di test Regia propone i casi da aggiungere, con un punteggio e i motivi, senza AI. I
// segnali, uno per tipo e per caso:
//   - changed: il caso verifica un elemento cambiato nella versione del ciclo (o il suo genitore);
//   - files: il caso verifica un elemento i cui commit hanno toccato file cambiati adesso;
//   - failed: l'ultima esecuzione conclusa del caso, negli ultimi 90 giorni, è fallita o bloccata;
//   - bugs: il caso verifica bug aperti;
//   - dependent: il caso è di un'applicazione che dipende da quella del ciclo (grafo);
//   - application: il caso è dell'applicazione del ciclo (pesa poco e da solo non basta).
// L'AI (funzione «regression», facoltativa) ordina e spiega; le proposte si conservano in
// test_regression_proposals e la persona sceglie quali aggiungere al ciclo.

// Pesi dei segnali.
const (
	riskChanged     = 5
	riskFiles       = 4
	riskFailed      = 3
	riskBug         = 2
	riskBugMax      = 4
	riskDependent   = 2
	riskDependentFr = 1 // dipendente non diretta
	riskApplication = 1

	// MaxRegression è il tetto di casi proposti.
	MaxRegression    = 40
	failedLookback   = 90 * 24 * time.Hour
	maxRegressionIDs = 5000
)

// Tipi di motivo.
const (
	ReasonChanged     = "changed"
	ReasonFiles       = "files"
	ReasonFailed      = "failed"
	ReasonBugs        = "bugs"
	ReasonDependent   = "dependent"
	ReasonApplication = "application"
)

// RiskReason è un motivo del punteggio. Il testo lo compone chi lo mostra, nella sua lingua.
type RiskReason struct {
	Kind   string     `json:"kind"`
	Points int        `json:"points"`
	Ref    string     `json:"ref,omitempty"`   // elemento cambiato, bug o applicazione
	Title  string     `json:"title,omitempty"` // il suo titolo
	Path   string     `json:"path,omitempty"`  // primo file in comune
	More   int        `json:"more,omitempty"`  // altri elementi o file oltre il primo
	At     *time.Time `json:"at,omitempty"`    // ultimo fallimento
	Via    string     `json:"via,omitempty"`   // relazione nel grafo
	Level  int        `json:"level,omitempty"` // distanza nel grafo
}

// Describe è il motivo in una riga, in italiano: è il dato che riceve il modello (l'interfaccia
// compone il testo nella lingua di chi guarda).
func (r RiskReason) Describe() string {
	more := ""
	if r.More > 0 {
		more = fmt.Sprintf(" (e altri %d)", r.More)
	}
	switch r.Kind {
	case ReasonChanged:
		return fmt.Sprintf("verifica %s «%s», cambiato in questa versione%s", r.Ref, r.Title, more)
	case ReasonFiles:
		return fmt.Sprintf("verifica lavoro che ha toccato file cambiati adesso: %s%s", r.Path, more)
	case ReasonFailed:
		if r.At != nil {
			return "fallito o bloccato nell'ultima esecuzione, il " + r.At.Format(time.DateOnly)
		}
		return "fallito o bloccato nell'ultima esecuzione"
	case ReasonBugs:
		return fmt.Sprintf("bug aperto %s «%s»%s", r.Ref, r.Title, more)
	case ReasonDependent:
		return fmt.Sprintf("applicazione dipendente %s «%s» (livello %d, %s)", r.Ref, r.Title, r.Level, r.Via)
	case ReasonApplication:
		return fmt.Sprintf("caso dell'applicazione %s", r.Title)
	}
	return r.Kind
}

// DependentApp è un'applicazione che dipende da quella del ciclo.
type DependentApp struct {
	ID, Key, Name, Via string
	Level              int
}

// RegressionInput sono i dati che il modulo non calcola da sé: cosa è cambiato (DevSecOps) e chi
// dipende dall'applicazione (architettura).
type RegressionInput struct {
	Changed    []string       // elementi con commit nella finestra
	Files      map[string]int // file cambiati nella finestra
	Dependents []DependentApp
}

// RegressionCandidate è un caso candidato.
type RegressionCandidate struct {
	CaseID  string       `json:"case_id"`
	CaseKey string       `json:"case_key"`
	Title   string       `json:"case_title"`
	Score   int          `json:"score"`
	Reasons []RiskReason `json:"reasons"`
}

type elemBrief struct{ id, key, title string }

// RegressionCandidates calcola i casi candidati per il ciclo, dal punteggio più alto; al massimo
// MaxRegression. Vede solo i casi e gli elementi che l'attore legge.
func (s *Service) RegressionCandidates(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycle *CycleView, in RegressionInput) ([]RegressionCandidate, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	g := &regressionGather{s: s, ctx: ctx, tx: tx, actor: actor, q: testsql.New(tx), cands: map[string]*RegressionCandidate{}, readable: map[string]bool{}}
	if err := g.addChanged(in); err != nil {
		return nil, err
	}
	if err := g.addTouchedFiles(in); err != nil {
		return nil, err
	}
	if err := g.addApplicationCases(cycle, in); err != nil {
		return nil, err
	}
	if len(g.cands) == 0 {
		return []RegressionCandidate{}, nil
	}
	pool, err := g.livePool(cycle)
	if err != nil {
		return nil, err
	}
	if err := g.addRecentFailures(pool); err != nil {
		return nil, err
	}
	if err := g.addOpenBugs(pool); err != nil {
		return nil, err
	}
	return g.rank(pool), nil
}

// regressionGather raccoglie i candidati e i motivi che li portano, con la cache dei permessi di lettura.
type regressionGather struct {
	s        *Service
	ctx      context.Context
	tx       pgx.Tx
	actor    engine.Actor
	q        *testsql.Queries
	cands    map[string]*RegressionCandidate
	readable map[string]bool
}

// get dà il candidato del caso, creandolo al primo motivo.
func (g *regressionGather) get(id string) *RegressionCandidate {
	c := g.cands[id]
	if c == nil {
		c = &RegressionCandidate{CaseID: id, Reasons: []RiskReason{}}
		g.cands[id] = c
	}
	return c
}

// canRead dice se l'attore legge l'elemento, ricordando la risposta.
func (g *regressionGather) canRead(id string) (bool, error) {
	ok, seen := g.readable[id]
	if seen {
		return ok, nil
	}
	ok, err := g.s.eng.CanRead(g.ctx, g.tx, g.actor, id)
	g.readable[id] = ok
	return ok, err
}

// addChanged: 1. elementi cambiati (e i loro genitori): i casi che li verificano.
func (g *regressionGather) addChanged(in RegressionInput) error {
	if len(in.Changed) == 0 {
		return nil
	}
	hits, err := verifiers(g.ctx, g.tx, in.Changed, true)
	if err != nil {
		return err
	}
	for caseID, els := range hits {
		r := RiskReason{Kind: ReasonChanged, Points: riskChanged}
		for _, el := range els {
			if ok, err := g.canRead(el.id); err != nil {
				return err
			} else if !ok {
				continue
			}
			if r.Ref == "" {
				r.Ref, r.Title = el.key, el.title
			} else {
				r.More++
			}
		}
		if r.Ref != "" {
			c := g.get(caseID)
			c.Reasons = append(c.Reasons, r)
		}
	}
	return nil
}

// addTouchedFiles: 2. file cambiati adesso toccati in passato dai commit di altri elementi.
func (g *regressionGather) addTouchedFiles(in RegressionInput) error {
	if len(in.Files) == 0 {
		return nil
	}
	paths := make([]string, 0, len(in.Files))
	for p := range in.Files {
		paths = append(paths, p)
	}
	files, err := g.q.CommitFilesOfOthers(g.ctx, testsql.CommitFilesOfOthersParams{Paths: paths, Changed: nonNil(in.Changed), RowLimit: maxRegressionIDs})
	if err != nil {
		return err
	}
	byElement := map[string][]string{}
	for _, f := range files {
		byElement[f.ElementID] = append(byElement[f.ElementID], f.Path)
	}
	ids := make([]string, 0, len(byElement))
	for id := range byElement {
		ids = append(ids, id)
	}
	hits, err := verifiers(g.ctx, g.tx, ids, false)
	if err != nil {
		return err
	}
	for caseID, els := range hits {
		files := map[string]bool{}
		for _, el := range els {
			for _, p := range byElement[el.id] {
				files[p] = true
			}
		}
		list := make([]string, 0, len(files))
		for p := range files {
			list = append(list, p)
		}
		// Prima il file cambiato da più commit adesso.
		sort.Slice(list, func(a, b int) bool {
			if in.Files[list[a]] != in.Files[list[b]] {
				return in.Files[list[a]] > in.Files[list[b]]
			}
			return list[a] < list[b]
		})
		if len(list) > 0 {
			c := g.get(caseID)
			c.Reasons = append(c.Reasons, RiskReason{Kind: ReasonFiles, Points: riskFiles, Path: list[0], More: len(list) - 1})
		}
	}
	return nil
}

// addApplicationCases: 3. casi dell'applicazione del ciclo e delle dipendenti.
func (g *regressionGather) addApplicationCases(cycle *CycleView, in RegressionInput) error {
	apps := []string{}
	dep := map[string]DependentApp{}
	if cycle.Application != nil {
		apps = append(apps, cycle.Application.ID)
	}
	for _, d := range in.Dependents {
		apps = append(apps, d.ID)
		dep[d.ID] = d
	}
	if len(apps) == 0 {
		return nil
	}
	cases, err := g.q.CasesOfApplications(g.ctx, testsql.CasesOfApplicationsParams{Apps: apps, RowLimit: maxRegressionIDs})
	if err != nil {
		return err
	}
	for _, row := range cases {
		caseID, app := row.CaseID, row.ApplicationID
		if d, ok := dep[app]; ok {
			pts := riskDependent
			if d.Level > 1 {
				pts = riskDependentFr
			}
			c := g.get(caseID)
			c.Reasons = append(c.Reasons, RiskReason{Kind: ReasonDependent, Points: pts, Ref: d.Key, Title: d.Name, Via: d.Via, Level: d.Level})
		} else {
			// Il caso dell'applicazione del ciclo entra fra i candidati, ma da solo questo
			// segnale non basta: resta se ha anche un fallimento, un bug o un altro segnale.
			c := g.get(caseID)
			c.Reasons = append(c.Reasons, RiskReason{Kind: ReasonApplication, Points: riskApplication, Ref: cycle.Application.Key, Title: cycle.Application.Title})
		}
	}
	return nil
}

// livePool tiene solo i casi vivi, non obsoleti, non già nel ciclo e leggibili, e ne completa chiave e titolo.
func (g *regressionGather) livePool(cycle *CycleView) ([]string, error) {
	ids := make([]string, 0, len(g.cands))
	for id := range g.cands {
		ids = append(ids, id)
	}
	liveRows, err := g.q.LiveRegressionCases(g.ctx, testsql.LiveRegressionCasesParams{Ids: ids, CycleID: cycle.ID, CaseType: CaseType})
	if err != nil {
		return nil, err
	}
	live := make([]elemBrief, len(liveRows))
	for i, r := range liveRows {
		live[i] = elemBrief{id: r.ID, key: sqlval.Deref(r.Ref), title: r.Title}
	}
	var pool []string
	for _, b := range live {
		if ok, err := g.canRead(b.id); err != nil {
			return nil, err
		} else if ok {
			c := g.cands[b.id]
			c.CaseKey, c.Title = b.key, b.title
			pool = append(pool, b.id)
		}
	}
	return pool, nil
}

// addRecentFailures: 4. ultimo esito concluso, se fallito o bloccato di recente.
func (g *regressionGather) addRecentFailures(pool []string) error {
	since := g.s.now().Add(-failedLookback)
	frows, err := g.q.LastConcludedRuns(g.ctx, pool)
	if err != nil {
		return err
	}
	for _, r := range frows {
		if at := r.At; (r.Status == "failed" || r.Status == "blocked") && at != nil && at.After(since) {
			t := at.UTC()
			g.cands[r.TestCaseID].Reasons = append(g.cands[r.TestCaseID].Reasons, RiskReason{Kind: ReasonFailed, Points: riskFailed, At: &t})
		}
	}
	return nil
}

// addOpenBugs: 5. bug aperti verificati dal caso.
func (g *regressionGather) addOpenBugs(pool []string) error {
	bugs, err := g.q.OpenBugsOfCases(g.ctx, testsql.OpenBugsOfCasesParams{Ids: pool, Relation: RelVerifies})
	if err != nil {
		return err
	}
	bugReason := map[string]*RiskReason{}
	for _, h := range bugs {
		if ok, err := g.canRead(h.ID); err != nil {
			return err
		} else if !ok {
			continue
		}
		r := bugReason[h.CaseID]
		if r == nil {
			r = &RiskReason{Kind: ReasonBugs, Points: riskBug, Ref: sqlval.Deref(h.Ref), Title: h.Title}
			bugReason[h.CaseID] = r
			continue
		}
		r.More++
		r.Points = min(riskBugMax, r.Points+1)
	}
	for id, r := range bugReason {
		g.cands[id].Reasons = append(g.cands[id].Reasons, *r)
	}
	return nil
}

// rank somma i punti, scarta chi ha solo il segnale dell'applicazione e ordina dal punteggio più alto.
func (g *regressionGather) rank(pool []string) []RegressionCandidate {
	out := []RegressionCandidate{}
	for _, id := range pool {
		c := g.cands[id]
		strong := false
		for _, r := range c.Reasons {
			c.Score += r.Points
			strong = strong || r.Kind != ReasonApplication
		}
		if !strong {
			continue // essere dell'applicazione da solo non basta
		}
		sort.SliceStable(c.Reasons, func(a, b int) bool { return c.Reasons[a].Points > c.Reasons[b].Points })
		out = append(out, *c)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Score != out[b].Score {
			return out[a].Score > out[b].Score
		}
		return out[a].CaseKey < out[b].CaseKey
	})
	if len(out) > MaxRegression {
		out = out[:MaxRegression]
	}
	return out
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// verifiers: per ogni caso di test, gli elementi fra quelli indicati (con i loro genitori se
// withParents) che verifica.
func verifiers(ctx context.Context, tx pgx.Tx, ids []string, withParents bool) (map[string][]elemBrief, error) {
	out := map[string][]elemBrief{}
	if len(ids) == 0 {
		return out, nil
	}
	q := testsql.New(tx)
	var rows []testsql.VerifiersOfChangedRow
	if withParents {
		var err error
		if rows, err = q.VerifiersOfChanged(ctx, testsql.VerifiersOfChangedParams{Ids: ids, Relation: RelVerifies, RowLimit: maxRegressionIDs}); err != nil {
			return nil, err
		}
	} else {
		direct, err := q.VerifiersOfElements(ctx, testsql.VerifiersOfElementsParams{Ids: ids, Relation: RelVerifies, RowLimit: maxRegressionIDs})
		if err != nil {
			return nil, err
		}
		for _, r := range direct {
			rows = append(rows, testsql.VerifiersOfChangedRow(r))
		}
	}
	for _, r := range rows {
		out[r.CaseID] = append(out[r.CaseID], elemBrief{id: r.ID, key: sqlval.Deref(r.Ref), title: r.Title})
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Proposte conservate

// RegressionProposal è un caso proposto per la regressione del ciclo.
type RegressionProposal struct {
	ID        string       `json:"id"`
	CaseID    string       `json:"case_id"`
	CaseKey   string       `json:"case_key"`
	CaseTitle string       `json:"case_title"`
	Score     int          `json:"score"`
	Reasons   []RiskReason `json:"reasons"`
	AI        bool         `json:"ai"`
	AIReason  string       `json:"ai_reason"`
	Status    string       `json:"status"`
	CreatedAt time.Time    `json:"created_at"`
}

// SaveRegression conserva le proposte, nell'ordine dato, e supera quelle ancora aperte della
// persona per il ciclo. aiReasons: caso → riga dell'AI (vuota senza AI).
func (s *Service) SaveRegression(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string, cands []RegressionCandidate, ai bool, aiReasons map[string]string) ([]RegressionProposal, error) {
	q := testsql.New(tx)
	if err := q.SupersedeProposals(ctx, testsql.SupersedeProposalsParams{CycleID: cycleID, MemberID: actor.MemberID}); err != nil {
		return nil, err
	}
	out := []RegressionProposal{}
	for i, c := range cands {
		reasons, _ := json.Marshal(c.Reasons)
		p := RegressionProposal{CaseID: c.CaseID, CaseKey: c.CaseKey, CaseTitle: c.Title, Score: c.Score, Reasons: c.Reasons, AI: ai, AIReason: aiReasons[c.CaseID]}
		row, err := q.InsertProposal(ctx, testsql.InsertProposalParams{CycleID: cycleID, CaseID: c.CaseID, Position: int32(i), Score: int32(c.Score),
			Reasons: reasons, Ai: ai, AiReason: p.AIReason, MemberID: actor.MemberID})
		if err != nil {
			return nil, err
		}
		p.ID, p.Status, p.CreatedAt = row.ID, row.Status, row.CreatedAt
		out = append(out, p)
	}
	return out, nil
}

// OpenRegression sono le proposte ancora aperte della persona per il ciclo (riaprendo la pagina
// non si ricalcola).
func (s *Service) OpenRegression(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string) ([]RegressionProposal, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(cycleID) {
		return nil, engine.NotFound("cycle", "", "ciclo inesistente")
	}
	rows, err := testsql.New(tx).OpenProposals(ctx, testsql.OpenProposalsParams{CycleID: cycleID, MemberID: actor.MemberID})
	if err != nil {
		return nil, err
	}
	all := make([]RegressionProposal, len(rows))
	for i, r := range rows {
		p := RegressionProposal{ID: r.ID, CaseID: r.CaseID, CaseKey: r.Ref, CaseTitle: r.Title, Score: int(r.Score), AI: r.Ai, AIReason: r.AiReason,
			Status: r.Status, CreatedAt: r.CreatedAt}
		_ = json.Unmarshal(r.Reasons, &p.Reasons)
		if p.Reasons == nil {
			p.Reasons = []RiskReason{}
		}
		all[i] = p
	}
	out := []RegressionProposal{}
	for _, p := range all {
		if p.CaseKey == "" {
			continue // caso cancellato nel frattempo
		}
		if ok, err := s.eng.CanRead(ctx, tx, actor, p.CaseID); err != nil {
			return nil, err
		} else if ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// RegressionDecision è l'esito di una proposta.
type RegressionDecision struct {
	ID     string
	Status string // accepted, discarded o failed
	Error  string
}

// DecideRegression registra gli esiti delle proposte aperte della persona.
func (s *Service) DecideRegression(ctx context.Context, tx pgx.Tx, actor engine.Actor, ds []RegressionDecision) error {
	q := testsql.New(tx)
	for _, d := range ds {
		var e *string
		if d.Error != "" {
			e = new(clip.TrimmedRunes(d.Error, 1000))
		}
		if err := q.DecideProposal(ctx, testsql.DecideProposalParams{ID: d.ID, Status: d.Status, Error: e, MemberID: actor.MemberID}); err != nil {
			return err
		}
	}
	return nil
}
