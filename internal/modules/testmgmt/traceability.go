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
	// Solo impact_id porta lavoro. Il collegamento storico di un rientro
	// non porta le epic del progetto annullato.
	all := map[string]*node{}
	order := []string{}
	q := testsql.New(tx)
	tree, err := q.TraceTree(ctx, testsql.TraceTreeParams{ProjectID: pr.ID, Linked: viewer != nil, Hidden: hidden})
	if err != nil {
		return nil, err
	}
	for _, r := range tree {
		if len(order) == 20000 {
			m.Truncated = true
			break
		}
		all[r.ID] = &node{id: r.ID, ref: r.Ref, title: r.Title, typeKey: r.TypeKey, typeName: r.TypeName, state: r.State,
			category: r.Category, parent: r.ParentID}
		order = append(order, r.ID)
	}
	// Le righe: epic, story e bug; più i requisiti del progetto.
	verifiable := map[string]bool{"epic": true, "story": true, "bug": true}
	ids := []string{}
	for _, id := range order {
		if verifiable[all[id].typeKey] {
			ids = append(ids, id)
		}
	}
	reqs, err := q.TraceRequirements(ctx, testsql.TraceRequirementsParams{ProjectID: pr.ID, Linked: viewer != nil, Hidden: hidden, RowLimit: maxTraceRows + 1})
	if err != nil {
		return nil, err
	}
	reqIDs := []string{}
	for _, r := range reqs {
		all[r.ID] = &node{id: r.ID, ref: r.Ref, title: r.Title, typeKey: "requirement", state: r.State, category: r.Category, source: r.SourceRef, method: r.VerificationMethod, typeName: i18n.Tc(ctx, "testing.trace.type.requirement")}
		reqIDs = append(reqIDs, r.ID)
	}
	targets := append(slices.Clone(ids), reqIDs...)
	if len(targets) > maxTraceRows {
		m.Truncated = true
		targets = targets[:maxTraceRows]
	}
	// I casi che verificano ciascun elemento.
	casesOf := map[string][]string{} // elemento → casi
	caseInfo := map[string]*TraceCase{}
	if len(targets) > 0 {
		links, err := q.TraceCaseLinks(ctx, testsql.TraceCaseLinksParams{Targets: targets, Relation: RelVerifies})
		if err != nil {
			return nil, err
		}
		for _, l := range links {
			casesOf[l.TargetID] = append(casesOf[l.TargetID], l.CaseID)
			if caseInfo[l.CaseID] == nil {
				caseInfo[l.CaseID] = &TraceCase{ID: l.CaseID, Key: l.Ref, Title: l.Title}
			}
		}
	}
	caseIDs := make([]string, 0, len(caseInfo))
	for id := range caseInfo {
		caseIDs = append(caseIDs, id)
	}
	slices.Sort(caseIDs)
	// Esito per caso e tipo di ciclo: l'ultimo, nei cicli del progetto (o senza progetto).
	outcome := map[string]map[string]string{} // caso → tipo → esito
	if len(caseIDs) > 0 {
		orows, err := q.TraceOutcomes(ctx, testsql.TraceOutcomesParams{CaseIds: caseIDs, ProjectID: pr.ID})
		if err != nil {
			return nil, err
		}
		for _, o := range orows {
			if outcome[o.TestCaseID] == nil {
				outcome[o.TestCaseID] = map[string]string{}
			}
			st := o.Outcome
			if st == "not_completed" {
				st = "no_run"
			}
			outcome[o.TestCaseID][o.CycleKind] = st
			if !slices.Contains(m.Kinds, o.CycleKind) {
				m.Kinds = append(m.Kinds, o.CycleKind)
			}
		}
	}
	// Difetti aperti: bug verificati dai casi (aperti), più quelli sotto la riga.
	bugsOfCase := map[string][]Ref{}
	if len(caseIDs) > 0 {
		brows, err := q.TraceBugsOfCases(ctx, testsql.TraceBugsOfCasesParams{CaseIds: caseIDs, Relation: RelVerifies})
		if err != nil {
			return nil, err
		}
		for _, b := range brows {
			bugsOfCase[b.CaseID] = append(bugsOfCase[b.CaseID], Ref{ID: b.BugID, Key: b.Ref, Title: b.Title})
		}
	}
	// I bug aperti nell'albero del progetto contano per ogni antenato.
	openBugs := map[string][]Ref{}
	for _, id := range order {
		n := all[id]
		if n.typeKey != "bug" || n.category == "done" || n.category == "cancelled" {
			continue
		}
		for p := id; p != ""; {
			openBugs[p] = append(openBugs[p], Ref{ID: n.id, Key: n.ref, Title: n.title})
			par := all[p].parent
			if all[par] == nil {
				break
			}
			p = par
		}
	}
	worse := func(a, b string) string {
		rank := map[string]int{"failed": 4, "blocked": 3, "no_run": 2, "passed": 1, "": 0}
		if rank[b] > rank[a] {
			return b
		}
		return a
	}
	// Il requisito di business: l'antenato più alto dentro il progetto.
	top := func(id string) *Ref {
		cur := all[id]
		for cur != nil && cur.parent != "" && all[cur.parent] != nil {
			cur = all[cur.parent]
		}
		if cur == nil || cur.id == id && cur.typeKey != "epic" && cur.typeKey != "story" && cur.typeKey != "bug" {
			return nil
		}
		if cur.typeKey == "requirement" {
			return nil
		}
		return &Ref{ID: cur.id, Key: cur.ref, Title: cur.title}
	}
	children := map[string][]string{}
	for _, id := range order {
		if p := all[id].parent; p != "" {
			children[p] = append(children[p], id)
		}
	}
	for _, id := range targets {
		n := all[id]
		caseSet := slices.Clone(casesOf[id])
		if n.typeKey == "epic" { // anche i casi delle story figlie
			for _, ch := range children[id] {
				caseSet = append(caseSet, casesOf[ch]...)
			}
		}
		slices.Sort(caseSet)
		caseSet = slices.Compact(caseSet)
		row := TraceRow{SourceKey: n.source, Method: n.method, Element: Ref{ID: n.id, Key: n.ref, Title: n.title}, Type: n.typeKey, TypeName: n.typeName, State: n.state,
			Cases: []TraceCase{}, Outcomes: map[string]string{}, OpenDefects: []Ref{}, Covered: len(caseSet) > 0}
		if n.typeKey != "requirement" {
			row.Business = top(id)
		}
		seenBug := map[string]bool{}
		addBug := func(b Ref) {
			if !seenBug[b.ID] {
				seenBug[b.ID] = true
				row.OpenDefects = append(row.OpenDefects, b)
			}
		}
		for _, b := range openBugs[id] {
			addBug(b)
		}
		for _, cid := range caseSet {
			c := *caseInfo[cid]
			last := ""
			for kind, st := range outcome[cid] {
				row.Outcomes[kind] = worse(row.Outcomes[kind], st)
				last = worse(last, st)
			}
			c.Outcome = last
			row.Cases = append(row.Cases, c)
			for _, b := range bugsOfCase[cid] {
				addBug(b)
			}
		}
		if f.OnlyUncovered && row.Covered {
			continue
		}
		if f.OnlyDefects && len(row.OpenDefects) == 0 {
			continue
		}
		m.Rows = append(m.Rows, row)
	}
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
