package testmgmt

import (
	"context"
	"encoding/csv"
	"io"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/i18n"
)

// Matrice di tracciabilità del progetto (docs/test-management.md): per ogni elemento verificabile dai casi
// (epic, story e bug sotto il progetto e i suoi work package) e per ogni requisito del progetto, i casi che lo
// verificano, l'ultimo esito per tipo di ciclo e i difetti aperti collegati. Le righe senza casi sono «non
// coperte» e stanno in cima.

// TraceCase è un caso che verifica la riga.
type TraceCase struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Title   string `json:"title"`
	Outcome string `json:"outcome"` // ultimo esito del caso in un ciclo del progetto; vuoto se non è mai stato pianificato
}

// TraceRow è una riga della matrice.
type TraceRow struct {
	SourceKey string `json:"source_key,omitempty"`
	Method    string `json:"verification_method,omitempty"`
	// Business: il requisito di business, cioè l'epic o l'antenato più alto della riga.
	Business    *Ref              `json:"business"`
	Element     Ref               `json:"element"`
	Type        string            `json:"type"`
	TypeName    string            `json:"type_name"`
	State       string            `json:"state"`
	Cases       []TraceCase       `json:"cases"`
	Outcomes    map[string]string `json:"outcomes"` // tipo di ciclo → esito peggiore dei casi: failed, blocked, no_run, passed
	OpenDefects []Ref             `json:"open_defects"`
	Covered     bool              `json:"covered"`
}

// Matrix è la matrice del progetto.
type Matrix struct {
	Truncated bool       `json:"truncated"`
	Project   Ref        `json:"project"`
	Kinds     []string   `json:"kinds"` // tipi di ciclo delle colonne degli esiti
	Rows      []TraceRow `json:"rows"`
	Summary   struct {
		Total       int `json:"total"`
		Uncovered   int `json:"uncovered"`
		WithDefects int `json:"with_defects"`
	} `json:"summary"`
}

// TraceFilter restringe le righe.
type TraceFilter struct {
	OnlyUncovered bool
	OnlyDefects   bool
}

const maxTraceRows = 3000

type node struct {
	source, method                                             string
	id, ref, title, typeKey, typeName, state, category, parent string
}

// Traceability costruisce la matrice del progetto.
func (s *Service) Traceability(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string, f TraceFilter) (*Matrix, error) {
	pr, err := s.TraceabilityScope(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	return s.buildMatrix(ctx, tx, Ref{ID: pr.ID, Key: pr.Key, Title: pr.Title}, f, &actor)
}

// TraceabilityScope verifica l'accesso alla matrice e al suo CSV senza costruire le righe.
func (s *Service) TraceabilityScope(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string) (*engine.Element, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	pr, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(projectRef))
	if err != nil {
		return nil, err
	}
	if pr.TypeKey != ProjectType {
		return nil, engine.NotFound("project", "", "progetto inesistente")
	}
	return pr, nil
}

// buildMatrix costruisce la matrice senza controllare chi chiede: lo fa il chiamante (Traceability, o il
// riepilogo da firmare, che vede chi deve decidere).
func (s *Service) buildMatrix(ctx context.Context, tx pgx.Tx, pr Ref, f TraceFilter, viewer *engine.Actor) (*Matrix, error) {
	m := &Matrix{Project: pr, Kinds: []string{KindSystem, KindAcceptance}, Rows: []TraceRow{}}

	// La vista di lavoro segue anche i legami leggibili con il demand. La
	// fotografia per la firma (senza viewer) resta nel perimetro del progetto.
	var hidden []string
	if viewer != nil {
		var err error
		hidden, err = s.eng.HiddenSpaces(ctx, tx, *viewer)
		if err != nil {
			return nil, err
		}
	}
	b := &traceBuild{ctx: ctx, q: testsql.New(tx), m: m, pr: pr, linked: viewer != nil, hidden: hidden, all: map[string]*node{}}
	if err := b.loadTree(); err != nil {
		return nil, err
	}
	if err := b.loadTargets(); err != nil {
		return nil, err
	}
	if err := b.loadCases(); err != nil {
		return nil, err
	}
	if err := b.loadOutcomes(); err != nil {
		return nil, err
	}
	if err := b.loadBugsOfCases(); err != nil {
		return nil, err
	}
	b.collectOpenBugs()
	b.buildRows(f)
	// Prima i non coperti, poi i difetti aperti; l'ordine d'origine resta dentro ogni gruppo.
	slices.SortStableFunc(m.Rows, func(a, b TraceRow) int {
		switch {
		case a.Covered != b.Covered:
			if !a.Covered {
				return -1
			}
			return 1
		}
		return 0
	})
	m.Summary.Total = len(m.Rows)
	for _, r := range m.Rows {
		if !r.Covered {
			m.Summary.Uncovered++
		}
		if len(r.OpenDefects) > 0 {
			m.Summary.WithDefects++
		}
	}
	return m, nil
}

// traceBuild tiene lo stato intermedio della costruzione della matrice di tracciabilità.
type traceBuild struct {
	ctx    context.Context
	q      *testsql.Queries
	m      *Matrix
	pr     Ref
	linked bool
	hidden []string

	all        map[string]*node
	order      []string
	targets    []string
	casesOf    map[string][]string // elemento → casi
	caseInfo   map[string]*TraceCase
	caseIDs    []string
	outcome    map[string]map[string]string // caso → tipo → esito
	bugsOfCase map[string][]Ref
	openBugs   map[string][]Ref
}

// loadTree legge l'albero del progetto. Solo impact_id porta lavoro: il collegamento storico di un rientro
// non porta le epic del progetto annullato.
func (b *traceBuild) loadTree() error {
	tree, err := b.q.TraceTree(b.ctx, testsql.TraceTreeParams{ProjectID: b.pr.ID, Linked: b.linked, Hidden: b.hidden})
	if err != nil {
		return err
	}
	for _, r := range tree {
		if len(b.order) == 20000 {
			b.m.Truncated = true
			break
		}
		b.all[r.ID] = &node{id: r.ID, ref: r.Ref, title: r.Title, typeKey: r.TypeKey, typeName: r.TypeName, state: r.State,
			category: r.Category, parent: r.ParentID}
		b.order = append(b.order, r.ID)
	}
	return nil
}

// loadTargets sceglie le righe: epic, story e bug; più i requisiti del progetto, fino al massimo di righe.
func (b *traceBuild) loadTargets() error {
	verifiable := map[string]bool{"epic": true, "story": true, "bug": true}
	ids := []string{}
	for _, id := range b.order {
		if verifiable[b.all[id].typeKey] {
			ids = append(ids, id)
		}
	}
	reqs, err := b.q.TraceRequirements(b.ctx, testsql.TraceRequirementsParams{ProjectID: b.pr.ID, Linked: b.linked, Hidden: b.hidden, RowLimit: maxTraceRows + 1})
	if err != nil {
		return err
	}
	reqIDs := []string{}
	for _, r := range reqs {
		b.all[r.ID] = &node{id: r.ID, ref: r.Ref, title: r.Title, typeKey: "requirement", state: r.State, category: r.Category, source: r.SourceRef, method: r.VerificationMethod, typeName: i18n.Tc(b.ctx, "testing.trace.type.requirement")}
		reqIDs = append(reqIDs, r.ID)
	}
	b.targets = append(slices.Clone(ids), reqIDs...)
	if len(b.targets) > maxTraceRows {
		b.m.Truncated = true
		b.targets = b.targets[:maxTraceRows]
	}
	return nil
}

// loadCases legge i casi che verificano ciascun elemento.
func (b *traceBuild) loadCases() error {
	b.casesOf = map[string][]string{}
	b.caseInfo = map[string]*TraceCase{}
	if len(b.targets) > 0 {
		links, err := b.q.TraceCaseLinks(b.ctx, testsql.TraceCaseLinksParams{Targets: b.targets, Relation: RelVerifies})
		if err != nil {
			return err
		}
		for _, l := range links {
			b.casesOf[l.TargetID] = append(b.casesOf[l.TargetID], l.CaseID)
			if b.caseInfo[l.CaseID] == nil {
				b.caseInfo[l.CaseID] = &TraceCase{ID: l.CaseID, Key: l.Ref, Title: l.Title}
			}
		}
	}
	b.caseIDs = make([]string, 0, len(b.caseInfo))
	for id := range b.caseInfo {
		b.caseIDs = append(b.caseIDs, id)
	}
	slices.Sort(b.caseIDs)
	return nil
}

// loadOutcomes legge l'esito per caso e tipo di ciclo: l'ultimo, nei cicli del progetto (o senza progetto).
func (b *traceBuild) loadOutcomes() error {
	b.outcome = map[string]map[string]string{}
	if len(b.caseIDs) == 0 {
		return nil
	}
	orows, err := b.q.TraceOutcomes(b.ctx, testsql.TraceOutcomesParams{CaseIds: b.caseIDs, ProjectID: b.pr.ID})
	if err != nil {
		return err
	}
	for _, o := range orows {
		if b.outcome[o.TestCaseID] == nil {
			b.outcome[o.TestCaseID] = map[string]string{}
		}
		st := o.Outcome
		if st == "not_completed" {
			st = "no_run"
		}
		b.outcome[o.TestCaseID][o.CycleKind] = st
		if !slices.Contains(b.m.Kinds, o.CycleKind) {
			b.m.Kinds = append(b.m.Kinds, o.CycleKind)
		}
	}
	return nil
}

// loadBugsOfCases legge i difetti aperti verificati dai casi.
func (b *traceBuild) loadBugsOfCases() error {
	b.bugsOfCase = map[string][]Ref{}
	if len(b.caseIDs) == 0 {
		return nil
	}
	brows, err := b.q.TraceBugsOfCases(b.ctx, testsql.TraceBugsOfCasesParams{CaseIds: b.caseIDs, Relation: RelVerifies})
	if err != nil {
		return err
	}
	for _, r := range brows {
		b.bugsOfCase[r.CaseID] = append(b.bugsOfCase[r.CaseID], Ref{ID: r.BugID, Key: r.Ref, Title: r.Title})
	}
	return nil
}

// collectOpenBugs conta i bug aperti dell'albero del progetto per ogni antenato.
func (b *traceBuild) collectOpenBugs() {
	b.openBugs = map[string][]Ref{}
	for _, id := range b.order {
		n := b.all[id]
		if n.typeKey != "bug" || n.category == "done" || n.category == "cancelled" {
			continue
		}
		for p := id; p != ""; {
			b.openBugs[p] = append(b.openBugs[p], Ref{ID: n.id, Key: n.ref, Title: n.title})
			par := b.all[p].parent
			if b.all[par] == nil {
				break
			}
			p = par
		}
	}
}

// worseOutcome dà l'esito peggiore tra due: fallito, bloccato, non eseguito, passato.
func worseOutcome(a, b string) string {
	rank := map[string]int{"failed": 4, "blocked": 3, "no_run": 2, "passed": 1, "": 0}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// top è il requisito di business: l'antenato più alto dentro il progetto.
func (b *traceBuild) top(id string) *Ref {
	cur := b.all[id]
	for cur != nil && cur.parent != "" && b.all[cur.parent] != nil {
		cur = b.all[cur.parent]
	}
	if cur == nil || cur.id == id && cur.typeKey != "epic" && cur.typeKey != "story" && cur.typeKey != "bug" {
		return nil
	}
	if cur.typeKey == "requirement" {
		return nil
	}
	return &Ref{ID: cur.id, Key: cur.ref, Title: cur.title}
}

// buildRows compone una riga per ogni elemento e tiene solo quelle che passano il filtro.
func (b *traceBuild) buildRows(f TraceFilter) {
	children := map[string][]string{}
	for _, id := range b.order {
		if p := b.all[id].parent; p != "" {
			children[p] = append(children[p], id)
		}
	}
	for _, id := range b.targets {
		n := b.all[id]
		caseSet := slices.Clone(b.casesOf[id])
		if n.typeKey == "epic" { // anche i casi delle story figlie
			for _, ch := range children[id] {
				caseSet = append(caseSet, b.casesOf[ch]...)
			}
		}
		slices.Sort(caseSet)
		caseSet = slices.Compact(caseSet)
		row := TraceRow{SourceKey: n.source, Method: n.method, Element: Ref{ID: n.id, Key: n.ref, Title: n.title}, Type: n.typeKey, TypeName: n.typeName, State: n.state,
			Cases: []TraceCase{}, Outcomes: map[string]string{}, OpenDefects: []Ref{}, Covered: len(caseSet) > 0}
		if n.typeKey != "requirement" {
			row.Business = b.top(id)
		}
		b.fillRow(&row, id, caseSet)
		if f.OnlyUncovered && row.Covered {
			continue
		}
		if f.OnlyDefects && len(row.OpenDefects) == 0 {
			continue
		}
		b.m.Rows = append(b.m.Rows, row)
	}
}

// fillRow riempie casi, esiti e difetti aperti di una riga, senza ripetere lo stesso difetto.
func (b *traceBuild) fillRow(row *TraceRow, id string, caseSet []string) {
	seenBug := map[string]bool{}
	addBug := func(bug Ref) {
		if !seenBug[bug.ID] {
			seenBug[bug.ID] = true
			row.OpenDefects = append(row.OpenDefects, bug)
		}
	}
	for _, bug := range b.openBugs[id] {
		addBug(bug)
	}
	for _, cid := range caseSet {
		c := *b.caseInfo[cid]
		last := ""
		for kind, st := range b.outcome[cid] {
			row.Outcomes[kind] = worseOutcome(row.Outcomes[kind], st)
			last = worseOutcome(last, st)
		}
		c.Outcome = last
		row.Cases = append(row.Cases, c)
		for _, bug := range b.bugsOfCase[cid] {
			addBug(bug)
		}
	}
}

// WriteCSV scrive la matrice in CSV (punto e virgola, con BOM, come le altre esportazioni).
func (m *Matrix) WriteCSV(ctx context.Context, w io.Writer) error {
	if _, err := io.WriteString(w, "\xEF\xBB\xBF"); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	t := func(k string) string { return i18n.Tc(ctx, k) }
	head := []string{t("testing.trace.col.business"), t("testing.trace.col.functional"), t("testing.trace.col.type"), t("testing.trace.col.state"), t("testing.trace.col.cases")}
	for _, k := range m.Kinds {
		head = append(head, t("testing.trace.kind."+k))
	}
	head = append(head, t("testing.trace.col.defects"), t("testing.trace.col.coverage"), t("testing.trace.col.source"), t("testing.trace.col.method"))
	if err := cw.Write(head); err != nil {
		return err
	}
	for _, r := range m.Rows {
		business := ""
		if r.Business != nil {
			business = r.Business.Key + " " + r.Business.Title
		}
		cases := make([]string, 0, len(r.Cases))
		for _, c := range r.Cases {
			cases = append(cases, c.Key)
		}
		line := []string{business, r.Element.Key + " " + r.Element.Title, r.TypeName, r.State, strings.Join(cases, ", ")}
		for _, k := range m.Kinds {
			v := ""
			if o := r.Outcomes[k]; o != "" {
				v = t("testing.trace.outcome." + o)
			}
			line = append(line, v)
		}
		defects := make([]string, 0, len(r.OpenDefects))
		for _, d := range r.OpenDefects {
			defects = append(defects, d.Key)
		}
		cov := t("testing.trace.uncovered")
		if r.Type == "requirement" {
			cov = t("testing.trace.noCase")
		}
		if r.Covered {
			cov = t("testing.trace.covered")
		}
		line = append(line, strings.Join(defects, ", "), cov, r.SourceKey, r.Method)
		if err := cw.Write(line); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
