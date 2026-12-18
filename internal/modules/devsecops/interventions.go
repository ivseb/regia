package devsecops

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/sqlval"
)

// Interventi: le vulnerabilità viste da chi deve agire. Ogni vulnerabilità sta in un posto solo:
//
//	todo     serve qualcuno che agisca
//	ready    è già corretta in una versione che non è ancora in produzione: aspetta il rilascio
//	nofix    nessuno ha ancora pubblicato una correzione
//	decided  non ci riguarda, o c'è un'eccezione in vigore

// Intervention è una riga del pannello.
type Intervention struct {
	PriorityDistinct int               `json:"priority_distinct"`
	Assignees        []string          `json:"assignees,omitempty"`
	ReleaseOwners    []CVEReleaseOwner `json:"release_owners,omitempty"`
	Change           string            `json:"change,omitempty"`
	CriticalSince    *time.Time        `json:"critical_since,omitempty"`
	ID               string            `json:"id"`
	State            string            `json:"state"`
	// Kind: library, image, vendor (software di terze parti: si aggiorna il prodotto), version (la versione che
	// la corregge), secret, code, config, license, manual, decision.
	Kind      string  `json:"kind"`
	ServiceID string  `json:"service_id"`
	Service   string  `json:"service"`
	AppID     *string `json:"application_id"`
	AppRef    *string `json:"application_ref"`
	App       *string `json:"application"`
	Origin    string  `json:"origin"`
	TeamID    *string `json:"team_id"`
	Team      *string `json:"team"`
	Supplier  *string `json:"supplier"`

	Package string `json:"package"`
	Current string `json:"current"`
	Target  string `json:"target"`
	// Jump: patch, minor, major; un major può chiedere modifiche al codice. Notes: dove leggere le note di rilascio.
	Jump  string       `json:"jump"`
	Notes *ReleaseLink `json:"notes"`
	Title string       `json:"title"` // il testo del rilievo, per ciò che non è una libreria
	File  string       `json:"file"`
	Line  int          `json:"line"`

	// Count: le vulnerabilità che la riga chiude. Distinct: quelle non già contate in un'altra riga, per i totali.
	Count       int        `json:"count"`
	Distinct    int        `json:"distinct"`
	Critical    int        `json:"critical"`
	High        int        `json:"high"`
	KEV         bool       `json:"kev"`
	MaxSeverity string     `json:"max_severity"`
	DueAt       *time.Time `json:"due_at"`
	Overdue     bool       `json:"overdue"`
	FindingIDs  []string   `json:"finding_ids"`
	CVEs        []string   `json:"cves"`
	CVECount    int        `json:"cve_count"`
	tally       vulnTally  // le CVE della riga, per i totali; nil se la riga è un rilievo solo
	free        vulnTally  // tra quelle, le CVE che nessuno ha in carico
	// Important: la riga si mostra di partenza (critiche e alte, rilievi del codice, già corrette, sfruttate); le
	// medie e basse restano dietro «Anche medie e basse». La regola sta qui, per la pagina e per «Da fare».
	Important bool `json:"important"`

	// Update: la proposta aperta o in coda che lo risolve.
	Update *InterventionUpdate `json:"update"`
	// Per «ready»: dove gira già la versione corretta, il rilascio che la porta e quando è previsto.
	Where      []string   `json:"where"`
	Release    string     `json:"release"` // chiave del rilascio nel pannello Rilasci
	ReleaseOf  string     `json:"release_title"`
	PlannedFor *time.Time `json:"planned_for"`
	// Per «decided»: fino a quando vale la decisione, e il suo codice (VEX-n, EV-n).
	Until    *string    `json:"until"`
	Decision string     `json:"decision"`
	Path     *DepPath   `json:"path"`
	FirstAt  *time.Time `json:"first_seen"`
	// Pending: la correzione è già in preparazione (stadio in lavorazione).
	InProgress bool `json:"in_progress"`
}

// InterventionUpdate è la proposta di aggiornamento che tocca il pacchetto.
type InterventionUpdate struct {
	ID       string  `json:"id"`
	Ref      string  `json:"ref"`
	State    string  `json:"state"` // open | pending_approval
	URL      *string `json:"url"`
	Engine   string  `json:"engine"`
	Packages int     `json:"packages"`
	// Failed: la proposta è aperta e i suoi controlli falliscono.
	Failed bool `json:"failed"`
	Days   int  `json:"days"`
}

// InterventionList è il pannello Vulnerabilità.
type InterventionList struct {
	Operations *CVEOperations `json:"operations,omitempty"`
	Items      []Intervention `json:"items"`
	// Counts: le vulnerabilità diverse per stato.
	Counts    map[string]int `json:"counts"`
	Truncated bool           `json:"truncated"`
	// Manual: i rilievi inseriti a mano ancora aperti, che non stanno su un servizio.
	Manual int `json:"manual"`
	// Unowned: quelle da gestire che nessuno ha in carico, lo stesso conto di «Da fare».
	Unowned UnownedVulns `json:"unowned"`
}

// Stati di un intervento.
const (
	InterventionTodo    = "todo"
	InterventionReady   = "ready"
	InterventionNoFix   = "nofix"
	InterventionDecided = "decided"
)

// aheadVersions sono le versioni analizzate più avanti di quella in produzione, dalla più vicina a uscire:
// attesa, approvata, candidata, pubblicata, già in un altro ambiente. Senza produzione non c'è «più avanti».
func (b *boardService) aheadVersions() []string {
	p := b.prod()
	if p == nil {
		// Niente in produzione: il riferimento è la versione pubblicata; più avanti ci sono solo le candidate.
		out := []string{}
		for _, v := range b.Candidates {
			if b.scan(v.Version) != nil {
				out = append(out, v.Version)
			}
		}
		return out
	}
	out := []string{}
	add := func(v string) {
		if v != "" && !strings.EqualFold(v, p.Version) && b.scan(v) != nil && !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, v) }) {
			out = append(out, v)
		}
	}
	for _, w := range b.Waiting {
		if w.Production {
			add(w.Version)
		}
	}
	for _, v := range b.Candidates {
		add(v.Version)
	}
	for _, v := range b.Releases {
		if v.At.After(p.Since) {
			add(v.Version)
		}
	}
	for i := len(b.Running) - 1; i >= 0; i-- {
		if r := b.Running[i]; !r.Production && r.Since.After(p.Since) {
			add(r.Version)
		}
	}
	// Anche un'altra produzione già aggiornata: la correzione c'è, manca l'installazione qui.
	for _, r := range b.Running {
		if r.Production && r.Since.After(p.Since) {
			add(r.Version)
		}
	}
	return out
}

type versionCoverage struct {
	findings map[string]bool
	scanners map[string]bool
}

// versionSets controlla sia la presenza della CVE sia la copertura della
// fonte originaria. Un report vuoto di un altro scanner non basta.
func versionSets(ctx context.Context, tx pgx.Tx, svcs, vers []string) (map[string]versionCoverage, error) {
	rows, err := tx.Query(ctx, `with want as (select * from unnest($1::uuid[], $2::text[]) as w(sid, v)),
		rep as (select distinct on (w.sid, w.v, r.scanner) w.sid, w.v, r.id,r.scanner from want w join vuln_reports r on r.service_id = w.sid and lower(r.version) = w.v
			order by w.sid, w.v, r.scanner, r.scanned_at desc,r.received_at desc,r.id desc)
		select rep.sid::text || '|' || rep.v, array_agg(distinct f.cve || '|' || lower(coalesce(f.package, ''))) filter (where f.cve is not null),array_agg(distinct rep.scanner)
		from rep left join vuln_report_findings l on l.report_id = rep.id left join findings f on f.id = l.finding_id group by 1`, svcs, vers)
	if err != nil {
		return nil, err
	}
	out := map[string]versionCoverage{}
	var key string
	var keys, scanners []string
	_, err = pgx.ForEachRow(rows, []any{&key, &keys, &scanners}, func() error {
		info := versionCoverage{findings: map[string]bool{}, scanners: map[string]bool{}}
		for _, k := range keys {
			info.findings[k] = true
		}
		for _, scanner := range scanners {
			info.scanners[scanner] = true
		}
		out[key] = info
		return nil
	})
	return out, err
}

// InterventionFilter restringe il pannello per applicazione, origine e gravità.
// Le due viste usano la stessa regola. Solo una scansione della fonte
// originale può confermare la correzione in una versione successiva.
func fixedVersionLookup(ctx context.Context, tx pgx.Tx, by map[string]*boardService) (func(remedyRow) string, error) {
	// Le versioni più avanti, per sapere che cosa è già corretto.
	ahead := map[string][]string{}
	var svcs, vers []string
	for id, b := range by {
		if b.Origin == "third_party" {
			continue
		}
		ahead[id] = b.aheadVersions()
		for _, v := range ahead[id] {
			svcs, vers = append(svcs, id), append(vers, strings.ToLower(v))
		}
	}
	sets, err := versionSets(ctx, tx, svcs, vers)
	if err != nil {
		return nil, err
	}
	return func(r remedyRow) string {
		for _, v := range ahead[r.ServiceID] {
			if set, ok := sets[r.ServiceID+"|"+strings.ToLower(v)]; ok && set.scanners[r.Source] && !set.findings[r.CVE+"|"+strings.ToLower(r.Pkg)] {
				return v
			}
		}
		return ""
	}, nil
}

type InterventionFilter struct {
	summaryOnly bool // i conteggi della home e della vista per CVE non richiedono installazioni e prove
	MatrixFilter
	Severity string
}

// InterventionsOf compone il pannello Vulnerabilità.
func (s *Service) InterventionsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl InterventionFilter) (*InterventionList, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	board, truncated, err := s.loadBoard(ctx, tx, actor.MemberID, fl.MatrixFilter)
	if err != nil {
		return nil, err
	}
	groups, err := s.relGroups(ctx, tx, board)
	if err != nil {
		return nil, err
	}
	out, err := s.interventions(ctx, tx, actor, fl, board, groups)
	if err != nil {
		return nil, err
	}
	out.Truncated = out.Truncated || truncated
	if fl.summaryOnly {
		return out, nil
	}
	if err := attachReleaseOwners(ctx, tx, out.Items); err != nil {
		return nil, err
	}
	out.Operations, err = s.cveOperations(ctx, tx, board)
	return out, err
}

func (s *Service) interventions(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl InterventionFilter, board []*boardService, groups []RelGroup) (*InterventionList, error) {
	by := map[string]*boardService{}
	for _, b := range board {
		by[b.ID] = b
	}
	vf := VulnFilter{Team: fl.Team, Application: fl.Application, Severity: fl.Severity, Origin: fl.Origin}
	rows, meta, err := s.remedyRows(ctx, tx, actor, vf)
	if err != nil {
		return nil, err
	}
	out := &InterventionList{Items: []Intervention{}, Counts: map[string]int{}, Truncated: meta.Truncated, Manual: meta.Manual}
	now := s.now()

	fixedVersion, err := fixedVersionLookup(ctx, tx, by)
	if err != nil {
		return nil, err
	}
	var todo, vendor []remedyRow
	type readyKey struct{ svc, version string }
	ready := map[readyKey][]remedyRow{}
	var readyOrder []readyKey
	for _, r := range rows {
		b := by[r.ServiceID]
		if b == nil {
			continue // fuori dal filtro della fotografia
		}
		if b.Origin == "third_party" {
			vendor = append(vendor, r)
			continue
		}
		fixed := fixedVersion(r)
		if fixed == "" {
			todo = append(todo, r)
			continue
		}
		k := readyKey{r.ServiceID, fixed}
		if _, ok := ready[k]; !ok {
			readyOrder = append(readyOrder, k)
		}
		ready[k] = append(ready[k], r)
	}

	base := func(b *boardService, state, kind string) Intervention {
		return Intervention{State: state, Kind: kind, ServiceID: b.ID, Service: b.Name, AppID: b.AppID, AppRef: b.AppRef, App: b.App, Origin: b.Origin,
			TeamID: b.TeamID, Team: b.Team, Supplier: b.Supplier, FindingIDs: []string{}, CVEs: []string{}, Where: []string{}, MaxSeverity: "info"}
	}
	sum := func(it *Intervention, rs []remedyRow) {
		seen, free := vulnTally{}, vulnTally{}
		for _, r := range rs {
			if r.Assignee != "" && !slices.Contains(it.Assignees, r.Assignee) {
				it.Assignees = append(it.Assignees, r.Assignee)
			}
			if r.Sev == "critical" && (it.CriticalSince == nil || r.First.Before(*it.CriticalSince)) {
				first := r.First
				it.CriticalSince = &first
			}
			if !r.Assigned {
				free.add(r.CVE, r.Sev)
			}
			if sevRank[r.Sev] > sevRank[it.MaxSeverity] {
				it.MaxSeverity = r.Sev
			}
			it.KEV = it.KEV || r.KEV
			if r.Due != nil && (it.DueAt == nil || r.Due.Before(*it.DueAt)) {
				d := r.Due.UTC()
				it.DueAt = &d
			}
			it.FindingIDs = append(it.FindingIDs, r.ID)
			seen.add(r.CVE, r.Sev)
		}
		it.Count = len(seen)
		it.Critical, it.High = seen.severities()
		it.tally, it.free = seen, free
		for c := range seen {
			it.CVEs = append(it.CVEs, c)
		}
		slices.Sort(it.CVEs)
		if it.CVECount = len(it.CVEs); it.CVECount > 12 {
			it.CVEs = it.CVEs[:12]
		}
		it.Overdue = it.DueAt != nil && it.DueAt.Before(now)
	}
	rowByID := make(map[string]remedyRow, len(rows))
	for _, r := range rows {
		rowByID[r.ID] = r
	}

	// Da fare e senza correzione: gli stessi gruppi dei rimedi.
	rem, _, _ := groupRemedies(todo, now)
	if err := s.remedyPaths(ctx, tx, rem); err != nil {
		return nil, err
	}
	for _, r := range rem {
		b := by[r.ServiceID]
		state, kind := InterventionTodo, r.Kind
		if r.Kind == RemedyNoFix {
			state, kind = InterventionNoFix, map[string]string{"image": RemedyImage}[r.Layer]
			if kind == "" {
				kind = RemedyLibrary
			}
		}
		it := base(b, state, kind)
		rs := make([]remedyRow, 0, len(r.FindingIDs))
		for _, id := range r.FindingIDs {
			rs = append(rs, rowByID[id])
		}
		sum(&it, rs)
		it.ID, it.Package, it.Current, it.Target, it.Path, it.Jump, it.Notes = r.ID, r.Package, r.Current, r.Target, r.Path, r.Jump, r.Release
		if r.Kind == RemedyLibrary {
			it.Update = b.updateFor(r.Package)
		}
		out.Items = append(out.Items, it)
	}
	// Software di terze parti: si aggiorna il prodotto, non la libreria.
	vs := map[string][]remedyRow{}
	for _, r := range vendor {
		vs[r.ServiceID] = append(vs[r.ServiceID], r)
	}
	for _, b := range board {
		rs := vs[b.ID]
		if len(rs) == 0 {
			continue
		}
		it := base(b, InterventionTodo, "vendor")
		sum(&it, rs)
		it.ID = b.ID + "|vendor"
		_, it.Current = b.reference()
		for i := range b.Updates {
			u := &b.Updates[i]
			it.Update = &InterventionUpdate{ID: u.ID, Ref: u.Ref, State: u.State, URL: u.URL, Engine: u.Engine, Packages: len(u.Packages), Days: u.Days}
			if len(u.Packages) > 0 {
				it.Target = u.Packages[0].To
			}
			break
		}
		if it.Update == nil && !slices.ContainsFunc(rs, func(r remedyRow) bool { return r.FixedIn != "" }) {
			it.State = InterventionNoFix // nessuna versione nuova e nessuna correzione a monte
		}
		out.Items = append(out.Items, it)
	}
	// Già corrette: una riga per versione che le porta.
	for _, k := range readyOrder {
		b := by[k.svc]
		it := base(b, InterventionReady, "version")
		sum(&it, ready[k])
		it.ID, it.Target = k.svc+"|ready|"+k.version, k.version
		if p := b.prod(); p != nil {
			it.Current = p.Version
		}
		for _, r := range b.Running {
			if strings.EqualFold(r.Version, k.version) {
				it.Where = append(it.Where, r.Env)
			}
		}
		for _, g := range groups {
			if slices.ContainsFunc(g.Components, func(c RelComponent) bool { return c.ServiceID == k.svc && strings.EqualFold(c.To, k.version) }) {
				it.Release, it.ReleaseOf, it.PlannedFor, it.Change = g.Key, g.Title, g.PlannedFor, g.Change
				break
			}
		}
		out.Items = append(out.Items, it)
	}
	if err := s.codeInterventions(ctx, tx, actor, vf, by, base, out); err != nil {
		return nil, err
	}
	if err := s.decidedInterventions(ctx, tx, actor, vf, by, base, out); err != nil {
		return nil, err
	}
	rank := map[string]int{InterventionTodo: 0, InterventionReady: 1, InterventionNoFix: 2, InterventionDecided: 3}
	slices.SortStableFunc(out.Items, func(a, c Intervention) int {
		if d := rank[a.State] - rank[c.State]; d != 0 {
			return d
		}
		if a.KEV != c.KEV {
			if a.KEV {
				return -1
			}
			return 1
		}
		if (a.DueAt == nil) != (c.DueAt == nil) {
			if a.DueAt != nil {
				return -1
			}
			return 1
		}
		if a.DueAt != nil && !a.DueAt.Equal(*c.DueAt) {
			return a.DueAt.Compare(*c.DueAt)
		}
		if d := sevRank[c.MaxSeverity] - sevRank[a.MaxSeverity]; d != 0 {
			return d
		}
		return c.Count - a.Count
	})
	for i := range out.Items {
		out.Items[i].Important = out.Items[i].important()
	}
	out.countOnce()
	out.countUnowned()
	return out, nil
}

// important dice se la riga si vede di partenza.
func (it *Intervention) important() bool {
	switch it.Kind {
	case "secret", "code", "config", "license":
		return true
	}
	return it.State == InterventionReady || it.KEV || it.Critical+it.High > 0 || it.MaxSeverity == "critical" || it.MaxSeverity == "high"
}

// countUnowned conta le vulnerabilità da gestire che nessuno ha in carico: da correggere o senza correzione (di
// quelle qualcuno deve decidere), tra le righe che la pagina mostra di partenza. Le già corrette e le decise non
// chiedono niente. È l'unico punto dove si calcola: lo leggono la pagina Vulnerabilità e «Da fare».
func (l *InterventionList) countUnowned() {
	seen := map[string]bool{}
	for _, it := range l.Items {
		if !it.Important || it.State != InterventionTodo && it.State != InterventionNoFix {
			continue
		}
		for id, sev := range it.free {
			if k := it.ServiceID + "|" + id; !seen[k] {
				seen[k] = true
				l.Unowned.Open++
				if sev == "critical" {
					l.Unowned.Critical++
				}
			}
		}
	}
}

// countOnce riempie Distinct e i totali. Una CVE in due pacchetti può stare in due righe: nei totali conta una
// volta, nello stato che chiede di più e nella riga più grave.
func (l *InterventionList) countOnce() {
	order := make([]*Intervention, len(l.Items))
	for i := range l.Items {
		order[i] = &l.Items[i]
	}
	rank := map[string]int{InterventionTodo: 0, InterventionNoFix: 1, InterventionReady: 2, InterventionDecided: 3}
	slices.SortStableFunc(order, func(a, b *Intervention) int {
		if d := rank[a.State] - rank[b.State]; d != 0 {
			return d
		}
		return sevRank[b.MaxSeverity] - sevRank[a.MaxSeverity]
	})
	seen := map[string]bool{}
	// Un duplicato in un gruppo nascosto non deve sottrarre una CVE
	// al perimetro prioritario visibile.
	priority := map[string]bool{}
	for _, it := range order {
		if it.tally == nil {
			it.Distinct = it.Count
			if it.Important {
				it.PriorityDistinct = it.Count
			}
		}
		for cve := range it.tally {
			k := it.ServiceID + "|" + cve
			if it.Important && !priority[k] {
				priority[k] = true
				it.PriorityDistinct++
			}
			if !seen[k] {
				seen[k] = true
				it.Distinct++
			}
		}
		l.Counts[it.State] += it.Distinct
	}
}

// updateFor è la proposta che aggiorna il pacchetto; quella con la pull request aperta viene prima.
func (b *boardService) updateFor(pkg string) *InterventionUpdate {
	var best *InterventionUpdate
	for i := range b.Updates {
		u := &b.Updates[i]
		if !slices.ContainsFunc(u.Packages, func(p DepPackage) bool { return strings.EqualFold(p.Name, pkg) }) || best != nil && (best.State == "open" || u.State != "open") {
			continue
		}
		best = &InterventionUpdate{ID: u.ID, Ref: u.Ref, State: u.State, URL: u.URL, Engine: u.Engine, Packages: len(u.Packages), Days: u.Days}
		for _, x := range b.Branches {
			if x.Ref == u.Ref {
				best.Failed = x.Pipeline.State == PipelineFailed
			}
		}
	}
	return best
}

// codeInterventions: segreti, codice, configurazione, licenze e rilievi a mano, uno per riga.
func (s *Service) codeInterventions(ctx context.Context, tx pgx.Tx, actor engine.Actor, vf VulnFilter, by map[string]*boardService,
	base func(*boardService, string, string) Intervention, out *InterventionList) error {
	vf.Category, vf.Stage = "code", "open"
	items, err := s.allVulns(ctx, tx, actor, vf)
	if err != nil {
		return err
	}
	for _, v := range items {
		b := by[sqlval.Deref(v.ServiceID)]
		if b == nil {
			continue
		}
		it := base(b, InterventionTodo, v.Category)
		it.ID, it.Title, it.Package, it.File, it.Line, it.Count, it.MaxSeverity, it.DueAt, it.Overdue = v.ID, sqlval.Deref(v.Description), v.CVE, v.File, v.Line, 1, v.Severity, v.DueAt, v.Overdue
		if it.Title == "" {
			it.Title = v.CVE
		}
		if v.AssigneeID == nil {
			it.free = vulnTally{v.ID: v.Severity}
		}
		it.Team, it.TeamID, it.FindingIDs, it.CVEs, it.CVECount, it.InProgress = v.Team, v.TeamID, []string{v.ID}, []string{v.CVE}, 1, v.Stage != "open"
		countSeverity(&it, v.Severity)
		out.Items = append(out.Items, it)
	}
	return nil
}

// allVulns legge l'elenco pagina per pagina, senza escludere le decisioni in coda.
func (s *Service) allVulns(ctx context.Context, tx pgx.Tx, actor engine.Actor, vf VulnFilter) ([]VulnItem, error) {
	var out []VulnItem
	for vf.Limit, vf.Offset = 200, 0; ; vf.Offset += 200 {
		l, err := s.ListVulns(ctx, tx, actor, vf)
		if err != nil {
			return nil, err
		}
		out = append(out, l.Items...)
		if len(l.Items) == 0 || len(out) >= l.Total {
			break
		}
	}
	return out, nil
}

func countSeverity(it *Intervention, sev string) {
	switch sev {
	case "critical":
		it.Critical++
	case "high":
		it.High++
	}
}

// decidedInterventions: le decisioni in vigore (non ci riguarda, eccezione), una riga per decisione e servizio.
func (s *Service) decidedInterventions(ctx context.Context, tx pgx.Tx, actor engine.Actor, vf VulnFilter, by map[string]*boardService,
	base func(*boardService, string, string) Intervention, out *InterventionList) error {
	pos := map[string]int{}
	for _, stage := range []string{"not_affected", "exception"} {
		vf.Category, vf.Stage = "all", stage
		items, err := s.allVulns(ctx, tx, actor, vf)
		if err != nil {
			return err
		}
		for _, v := range items {
			b := by[sqlval.Deref(v.ServiceID)]
			if b == nil {
				continue
			}
			code := sqlval.Deref(v.Statement)
			if stage == "exception" {
				code = sqlval.Deref(v.Exception)
			}
			id := b.ID + "|" + stage + "|" + code + "|" + sqlval.Deref(v.Package)
			i, ok := pos[id]
			if !ok {
				it := base(b, InterventionDecided, "decision")
				it.ID, it.Package, it.Title, it.Decision, it.Until = id, sqlval.Deref(v.Package), stage, code, v.ExcUntil
				i = len(out.Items)
				pos[id] = i
				out.Items = append(out.Items, it)
			}
			it := &out.Items[i]
			it.FindingIDs = append(it.FindingIDs, v.ID)
			key := v.CVE
			if v.Category != "vulnerability" {
				key = v.ID
			}
			if it.tally == nil {
				it.tally = vulnTally{}
			}
			it.tally.add(key, v.Severity)
			it.Count = len(it.tally)
			it.Critical, it.High = it.tally.severities()
			if !slices.Contains(it.CVEs, v.CVE) && len(it.CVEs) < 12 {
				it.CVEs = append(it.CVEs, v.CVE)
				it.CVECount++
			}
			if sevRank[v.Severity] > sevRank[it.MaxSeverity] {
				it.MaxSeverity = v.Severity
			}
		}
	}
	// La scadenza di un «non ci riguarda» sta nella dichiarazione.
	rows, err := tx.Query(ctx, "select 'VEX-' || number, to_char(until, 'YYYY-MM-DD') from vuln_statements where revoked_at is null")
	if err != nil {
		return err
	}
	until := map[string]string{}
	var code, day string
	if _, err := pgx.ForEachRow(rows, []any{&code, &day}, func() error { until[code] = day; return nil }); err != nil {
		return err
	}
	for _, i := range pos {
		if d, ok := until[out.Items[i].Decision]; ok && out.Items[i].Until == nil {
			day := d
			out.Items[i].Until = &day
		}
	}
	return nil
}
