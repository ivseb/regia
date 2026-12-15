package testmgmt

import (
	"context"
	"encoding/csv"
	"io"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	number                                                     int64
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
	rows, err := tx.Query(ctx, `with recursive roots as (
			select $1::uuid as id union select element_id from ext_work_package where project_id = $1::uuid
			union select i.id from ext_work_package w
			join elements wp on wp.tenant_id=w.tenant_id and wp.id=w.element_id
			join elements i on i.tenant_id=w.tenant_id and i.id=w.impact_id
			join ext_impact x on x.tenant_id=w.tenant_id and x.element_id=i.id
			join project_requests r on r.tenant_id=w.tenant_id and r.request_id=x.request_id and r.project_id=w.project_id
			join elements d on d.tenant_id=r.tenant_id and d.id=r.request_id
			where $2 and w.project_id=$1 and wp.deleted_at is null and i.deleted_at is null and d.deleted_at is null
			  and (wp.confidential_root_id is null or conf_viewer_ok(wp.confidential_root_id))
			  and (i.confidential_root_id is null or conf_viewer_ok(i.confidential_root_id))
			  and (d.confidential_root_id is null or conf_viewer_ok(d.confidential_root_id))
			  and not (array[wp.space_id,i.space_id,d.space_id] && coalesce($3::uuid[],'{}'))
		), tree as (
			select e.id, 1 as depth from elements e where e.parent_id in (select id from roots) and e.deleted_at is null
			union all
			select c.id, t.depth + 1 from elements c join tree t on c.parent_id = t.id where c.deleted_at is null and t.depth < 8
		)
		select e.id::text, coalesce(e.ref, ''), e.title, et.key, et.name, coalesce(o.name, ''), coalesce(o.category, ''), coalesce(e.parent_id::text, ''), coalesce(e.number, 0)
		from (select distinct id from tree) tree join elements e on e.tenant_id = app_tenant() and e.id = tree.id
		join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.number is not null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		  and not (sp.id = any(coalesce($3::uuid[],'{}')))
		order by e.number,e.id limit 20001`, pr.ID, viewer != nil, hidden)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n node
		if err := rows.Scan(&n.id, &n.ref, &n.title, &n.typeKey, &n.typeName, &n.state, &n.category, &n.parent, &n.number); err != nil {
			rows.Close()
			return nil, err
		}
		if len(order) == 20000 {
			m.Truncated = true
			continue
		}
		all[n.id] = &n
		order = append(order, n.id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Le righe: epic, story e bug; più i requisiti del progetto.
	verifiable := map[string]bool{"epic": true, "story": true, "bug": true}
	ids := []string{}
	for _, id := range order {
		if verifiable[all[id].typeKey] {
			ids = append(ids, id)
		}
	}
	rq, err := tx.Query(ctx, `select e.id::text, coalesce(e.ref, ''), e.title, 'requirement', coalesce(o.name, ''), coalesce(o.category, ''), e.number, coalesce(src.ref,''), x.verification_method
		from ext_requirement x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		join elements src on src.tenant_id=x.tenant_id and src.id=coalesce(x.project_id,x.request_id)
		where (x.project_id = $1 or ($2 and x.project_id is null and x.request_id in
		  (select request_id from project_requests where project_id=$1)))
		  and e.number is not null and src.deleted_at is null
		  and (src.confidential_root_id is null or conf_viewer_ok(src.confidential_root_id))
		  and not (array[sp.id,src.space_id] && coalesce($3::uuid[],'{}'))
		order by e.number,e.id limit $4`, pr.ID, viewer != nil, hidden, maxTraceRows+1)
	if err != nil {
		return nil, err
	}
	reqIDs := []string{}
	for rq.Next() {
		var n node
		if err := rq.Scan(&n.id, &n.ref, &n.title, &n.typeKey, &n.state, &n.category, &n.number, &n.source, &n.method); err != nil {
			rq.Close()
			return nil, err
		}
		n.typeName = i18n.Tc(ctx, "testing.trace.type.requirement")
		all[n.id] = &n
		reqIDs = append(reqIDs, n.id)
	}
	if err := rq.Err(); err != nil {
		return nil, err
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
		crows, err := tx.Query(ctx, `select r.target_id::text, c.id::text, coalesce(c.ref, ''), c.title
			from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $2
			join elements c on c.tenant_id = r.tenant_id and c.id = r.source_id and c.deleted_at is null and c.number is not null
				and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id))
			join spaces sc on sc.tenant_id = c.tenant_id and sc.id = c.space_id
			left join options oc on oc.tenant_id = c.tenant_id and oc.id = c.state_id
			where r.target_id = any($1::uuid[]) and coalesce(oc.category, '') <> 'cancelled' order by c.number`, targets, RelVerifies)
		if err != nil {
			return nil, err
		}
		var t, cid, ck, ct string
		if _, err := pgx.ForEachRow(crows, []any{&t, &cid, &ck, &ct}, func() error {
			casesOf[t] = append(casesOf[t], cid)
			if caseInfo[cid] == nil {
				caseInfo[cid] = &TraceCase{ID: cid, Key: ck, Title: ct}
			}
			return nil
		}); err != nil {
			return nil, err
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
		orows, err := tx.Query(ctx, `with latest as (
       select i.test_case_id,s.cycle_kind,i.status,
        dense_rank() over(partition by i.test_case_id,s.cycle_kind
          order by max_activity desc,s.id desc) as pos
       from (
        select test_case_id,test_set_id,status,tenant_id,
         max(coalesce(last_run_at,updated_at)) over(partition by tenant_id,test_case_id,test_set_id) as max_activity
        from test_set_items where test_case_id=any($1::uuid[]) and status<>'na'
       ) i join test_sets s on s.tenant_id=i.tenant_id and s.id=i.test_set_id
       where s.origin='native' and s.cycle_kind is not null and (s.project_element_id=$2 or s.project_element_id is null)
      )
      select test_case_id::text,cycle_kind,case
       when bool_or(status='failed') then 'failed'
       when bool_or(status='blocked') then 'blocked'
       when bool_or(status in ('no_run','not_completed')) then 'no_run'
       else 'passed' end
      from latest where pos=1 group by test_case_id,cycle_kind order by test_case_id,cycle_kind`, caseIDs, pr.ID)
		if err != nil {
			return nil, err
		}
		var cid, kind, st string
		if _, err := pgx.ForEachRow(orows, []any{&cid, &kind, &st}, func() error {
			if outcome[cid] == nil {
				outcome[cid] = map[string]string{}
			}
			if st == "not_completed" {
				st = "no_run"
			}
			outcome[cid][kind] = st
			if !slices.Contains(m.Kinds, kind) {
				m.Kinds = append(m.Kinds, kind)
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	// Difetti aperti: bug verificati dai casi (aperti), più quelli sotto la riga.
	bugsOfCase := map[string][]Ref{}
	if len(caseIDs) > 0 {
		brows, err := tx.Query(ctx, `select r.source_id::text, b.id::text, coalesce(b.ref, ''), b.title
			from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $2
			join elements b on b.tenant_id = r.tenant_id and b.id = r.target_id and b.deleted_at is null and b.number is not null
				and (b.confidential_root_id is null or conf_viewer_ok(b.confidential_root_id))
			join element_types bt on bt.tenant_id = b.tenant_id and bt.id = b.type_id and bt.key = 'bug'
			join spaces sb on sb.tenant_id = b.tenant_id and sb.id = b.space_id
			left join options ob on ob.tenant_id = b.tenant_id and ob.id = b.state_id
			where r.source_id = any($1::uuid[]) and coalesce(ob.category, '') not in ('done', 'cancelled')`, caseIDs, RelVerifies)
		if err != nil {
			return nil, err
		}
		var cid string
		var b Ref
		if _, err := pgx.ForEachRow(brows, []any{&cid, &b.ID, &b.Key, &b.Title}, func() error {
			bugsOfCase[cid] = append(bugsOfCase[cid], b)
			return nil
		}); err != nil {
			return nil, err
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
