package grc

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Copertura. Per ogni requisito valutabile di una normativa abilitata e per ogni perimetro
// in cui si applica (una "coppia"), lo stato è:
//   - covered: un controllo in esercizio che vale nel perimetro, con copertura piena ed
//     efficacia non negativa, ha un'evidenza valida (del perimetro o di tutto il tenant);
//   - partial: c'è un'evidenza valida, ma la copertura è parziale o l'efficacia parziale o
//     insufficiente;
//   - no_evidence: ci sono controlli ma nessuna evidenza valida;
//   - no_control: nessun controllo in esercizio copre il requisito nel perimetro;
//   - not_applicable: deciso a mano, con motivazione.
// La percentuale di copertura è covered / coppie applicabili. Le evidenze valgono una volta
// sola per tutti i requisiti, di tutte le normative, dei controlli a cui sono collegate.

// Stati di copertura, dal migliore al peggiore.
const (
	StCovered       = "covered"
	StPartial       = "partial"
	StNoEvidence    = "no_evidence"
	StNoControl     = "no_control"
	StNotApplicable = "not_applicable"
)

// StatusNames sono i nomi italiani degli stati di copertura.
var StatusNames = map[string]string{StCovered: "coperto", StPartial: "parziale", StNoEvidence: "senza evidenza valida",
	StNoControl: "senza controllo", StNotApplicable: "non applicabile"}

var statusRank = map[string]int{StCovered: 0, StPartial: 1, StNoEvidence: 2, StNoControl: 3, StNotApplicable: -1}

type fwModel struct {
	ID, Key, Name, VersionID, Version string
	reqs                              []*reqModel
}

type applRow struct {
	scope         string
	status        string
	rule          string
	justification string
	decidedBy     string
	decidedAt     time.Time
}

type ctrlMap struct {
	c        *ctrlModel
	coverage string
}

type reqModel struct {
	ID, Ref, Title, Kind, Summary, Parent string
	Assessable                            bool
	fw                                    *fwModel
	ruled                                 bool
	rows                                  []applRow
	maps                                  []ctrlMap
}

type ctrlModel struct {
	ID, Key, Title, Phase, PhaseCat            string
	OwnerID, Owner                             string
	Frequency, Effectiveness, Kind, Automation string
	AssessedAt                                 *time.Time
	collectors                                 []string
	rows                                       []applRow
	evidence                                   []*evModel
	reqs                                       []*reqModel
}

func (c *ctrlModel) operational() bool { return c.PhaseCat == "in_progress" }

// applies dice se il controllo vale nel perimetro: ovunque se non ha righe di applicabilità,
// altrimenti dove c'è una riga applicabile (o una del tenant), mai dove è non applicabile.
func (c *ctrlModel) applies(scope string) bool {
	if len(c.rows) == 0 {
		return true
	}
	tenant := false
	for _, r := range c.rows {
		if r.scope == scope {
			return r.status != "not_applicable"
		}
		if r.scope == tenantScope.id() && r.status != "not_applicable" {
			tenant = true
		}
	}
	return tenant
}

type evModel struct {
	ID, Key, Title, Kind, Collector, Status string
	Scope                                   string
	ValidFrom                               time.Time
	ValidUntil                              *time.Time
	ValidatedBy                             string
	ValidatedAt                             *time.Time
	Signature                               string
	Derived                                 bool // verifica di un requisito di progetto
	SourceKey                               string
}

func (e *evModel) valid(now time.Time) bool {
	return e.Status == "valid" && !e.ValidFrom.After(now) && (e.ValidUntil == nil || e.ValidUntil.After(now))
}

type model struct {
	now, notice time.Time
	settings    *Settings
	fws         []*fwModel
	reqs        map[string]*reqModel
	ctrls       map[string]*ctrlModel
	ctrlOrder   []*ctrlModel
	scopes      map[string]Scope
	// weights: peso del perimetro per la copertura pesata (applicazioni per criticità).
	weights map[string]int
}

// Pesi della copertura pesata: un'applicazione critica conta quattro volte una a bassa
// criticità; il tenant, le entità legali, i processi e le applicazioni senza criticità valgono
// come una media.
var criticalityWeight = map[string]int{"critical": 4, "high": 3, "medium": 2, "low": 1}

const defaultScopeWeight = 2

func (m *model) weight(scope string) int {
	if w, ok := m.weights[scope]; ok {
		return w
	}
	return defaultScopeWeight
}

// loadModel legge in una volta normative abilitate, requisiti, applicabilità, controlli ed
// evidenze del tenant.
func (s *Service) loadModel(ctx context.Context, tx pgx.Tx) (*model, error) {
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	m := &model{now: now, notice: now.AddDate(0, 0, st.ExpiryNoticeDays), settings: st,
		reqs: map[string]*reqModel{}, ctrls: map[string]*ctrlModel{}, scopes: map[string]Scope{tenantScope.id(): tenantScope}}

	q := grcsql.New(tx)
	versions, byVersion, err := m.loadFrameworks(ctx, q)
	if err != nil {
		return nil, err
	}
	if err := m.loadRequirements(ctx, q, versions, byVersion); err != nil {
		return nil, err
	}
	rules, err := s.loadRules(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, rl := range rules {
		if rl.inactive {
			continue
		}
		for _, id := range rl.reqIDs {
			if r := m.reqs[id]; r != nil {
				r.ruled = true
			}
		}
	}
	if err := m.loadControls(ctx, q); err != nil {
		return nil, err
	}
	if err := m.loadApplicability(ctx, q); err != nil {
		return nil, err
	}
	if err := s.loadEvidence(ctx, tx, m); err != nil {
		return nil, err
	}
	// Peso dei perimetri: la criticità dell'applicazione.
	m.weights = map[string]int{}
	apps, err := q.ApplicationCriticalities(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		if w, ok := criticalityWeight[a.Criticality]; ok {
			m.weights["application:"+a.ElementID] = w
		}
	}
	return m, nil
}

func (m *model) loadFrameworks(ctx context.Context, q *grcsql.Queries) ([]string, map[string]*fwModel, error) {
	rows, err := q.ActiveFrameworks(ctx)
	if err != nil {
		return nil, nil, err
	}
	byVersion := map[string]*fwModel{}
	var versions []string
	for _, row := range rows {
		f := &fwModel{ID: row.FrameworkID, Key: row.Key, Name: row.Name, VersionID: row.VersionID, Version: row.Version}
		m.fws = append(m.fws, f)
		byVersion[f.VersionID] = f
		versions = append(versions, f.VersionID)
	}
	return versions, byVersion, nil
}

func (m *model) loadRequirements(ctx context.Context, q *grcsql.Queries, versions []string, byVersion map[string]*fwModel) error {
	rows, err := q.VersionRequirements(ctx, versions)
	if err != nil {
		return err
	}
	for _, row := range rows {
		r := &reqModel{ID: row.ID, Ref: row.Ref, Title: row.Title, Kind: row.Kind, Summary: row.Summary, Parent: row.Parent, Assessable: row.Assessable}
		r.fw = byVersion[row.VersionID]
		r.fw.reqs = append(r.fw.reqs, r)
		m.reqs[r.ID] = r
	}
	return nil
}

// loadControls legge i controlli (anche in bozza o dismessi: il dettaglio li mostra; la
// copertura no) e i requisiti che coprono.
func (m *model) loadControls(ctx context.Context, q *grcsql.Queries) error {
	rows, err := q.ModelControls(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		c := &ctrlModel{ID: row.ID, Key: sqlval.Deref(row.Ref), Title: row.Title, Phase: row.Phase, PhaseCat: row.PhaseCategory, OwnerID: row.OwnerID,
			Owner: row.Owner, Frequency: row.Frequency, Effectiveness: row.Effectiveness, Kind: row.ControlKind, Automation: row.Automation,
			AssessedAt: row.AssessedAt, collectors: row.Collectors}
		m.ctrls[c.ID] = c
		m.ctrlOrder = append(m.ctrlOrder, c)
	}
	pairs, err := q.ControlRequirementPairs(ctx)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		c, r := m.ctrls[p.ControlElementID], m.reqs[p.RequirementID]
		if c != nil && r != nil {
			r.maps = append(r.maps, ctrlMap{c: c, coverage: p.Coverage})
			c.reqs = append(c.reqs, r)
		}
	}
	return nil
}

// loadApplicability legge l'applicabilità di requisiti e controlli, con i nomi dei perimetri.
func (m *model) loadApplicability(ctx context.Context, q *grcsql.Queries) error {
	rows, err := q.ApplicabilityRows(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		sc := tenantScope
		if row.Target != nil {
			sc = Scope{Kind: sqlval.Deref(row.ScopeKind), ID: *row.Target, Key: row.TargetKey, Name: row.TargetName}
		}
		m.scopes[sc.id()] = sc
		ar := applRow{scope: sc.id(), status: row.Status, rule: row.Rule, justification: row.Justification, decidedBy: row.DecidedBy, decidedAt: row.DecidedAt}
		subject := sqlval.Deref(row.Subject)
		if r := m.reqs[subject]; r != nil {
			r.rows = append(r.rows, ar)
		} else if c := m.ctrls[subject]; c != nil {
			c.rows = append(c.rows, ar)
		}
	}
	return nil
}

// loadEvidence legge le evidenze dei controlli e le verifiche dei requisiti di progetto che
// valgono come evidenze.
func (s *Service) loadEvidence(ctx context.Context, tx pgx.Tx, m *model) error {
	q := grcsql.New(tx)
	rows, err := q.ControlEvidenceRows(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		ev := &evModel{ID: row.ID, Key: sqlval.Deref(row.Ref), Title: row.Title, Kind: row.Kind, Collector: row.Collector, Status: row.Status,
			ValidFrom: row.ValidFrom, ValidUntil: row.ValidUntil, ValidatedBy: row.ValidatedBy, ValidatedAt: row.ValidatedAt, Signature: row.Signature}
		sc := tenantScope
		if row.Target != nil {
			sc = Scope{Kind: row.ScopeKind, ID: *row.Target, Key: row.TargetKey, Name: row.TargetName}
		}
		m.scopes[sc.id()] = sc
		ev.Scope = sc.id()
		if c := m.ctrls[row.ControlElementID]; c != nil {
			c.evidence = append(c.evidence, ev)
		}
	}

	// Verifiche dei requisiti di progetto collegati a un requisito normativo, a mano
	// (grc_requirement_links) o dalla voce del catalogo dei requisiti ("regulatory").
	links, err := q.VerifiedRequirementLinks(ctx)
	if err != nil {
		return err
	}
	byRef := map[string][]verif{}
	for _, l := range links {
		v := verif{id: l.ID, key: sqlval.Deref(l.Key), title: l.Title, app: l.App, appKey: l.AppKey, appName: l.AppName, by: l.VerifiedBy, sig: l.Signature, at: l.VerifiedAt}
		k := l.Fk + ":" + l.Ref
		if !containsVerif(byRef[k], v.id) {
			byRef[k] = append(byRef[k], v)
		}
	}
	if len(byRef) == 0 {
		return nil
	}
	for _, c := range m.ctrlOrder {
		seen := map[string]bool{}
		for _, r := range c.reqs {
			for _, v := range byRef[r.fw.Key+":"+r.Ref] {
				if seen[v.id] {
					continue
				}
				seen[v.id] = true
				sc := Scope{Kind: "application", ID: v.app, Key: v.appKey, Name: v.appName}
				m.scopes[sc.id()] = sc
				until := v.at.AddDate(0, 0, validityDays(c.Frequency, m.settings))
				at := v.at
				c.evidence = append(c.evidence, &evModel{ID: v.id, Key: v.key, Title: "Verifica: " + v.title, Kind: CollectorVerification,
					Collector: CollectorVerification, Status: "valid", Scope: sc.id(), ValidFrom: v.at, ValidUntil: &until,
					ValidatedBy: v.by, ValidatedAt: &at, Signature: v.sig, Derived: true, SourceKey: v.key})
			}
		}
	}
	return nil
}

type verif struct {
	id, key, title, app, appKey, appName, by, sig string
	at                                            time.Time
}

func containsVerif(vs []verif, id string) bool {
	for _, v := range vs {
		if v.id == id {
			return true
		}
	}
	return false
}

// pair è un requisito in un perimetro.
type pair struct {
	req      *reqModel
	scope    string
	status   string
	source   string // "tenant" (implicito), "rule:<chiave>", "manual"
	note     string
	controls []pairControl
	expiring bool
	weight   int
}

type pairControl struct {
	c        *ctrlModel
	coverage string
	evidence []*evModel
}

// pairs calcola le coppie di un requisito.
func (m *model) pairs(r *reqModel) []*pair {
	if !r.Assessable {
		return nil
	}
	type slot struct {
		row    applRow
		manual bool
	}
	slots := map[string]slot{}
	order := []string{}
	for _, row := range r.rows {
		manual := row.rule == ""
		if old, ok := slots[row.scope]; ok && old.manual && !manual {
			continue
		}
		if _, ok := slots[row.scope]; !ok {
			order = append(order, row.scope)
		}
		slots[row.scope] = slot{row, manual}
	}
	if _, ok := slots[tenantScope.id()]; !ok && !r.ruled {
		slots[tenantScope.id()] = slot{row: applRow{scope: tenantScope.id(), status: "applicable"}}
		order = append([]string{tenantScope.id()}, order...)
	}
	out := make([]*pair, 0, len(order))
	for _, sid := range order {
		sl := slots[sid]
		p := &pair{req: r, scope: sid, note: sl.row.justification, weight: m.weight(sid)}
		switch {
		case sl.manual:
			p.source = "manual"
		case sl.row.rule != "":
			p.source = "rule:" + sl.row.rule
		default:
			p.source = "tenant"
		}
		if sl.row.status == "not_applicable" {
			p.status = StNotApplicable
			out = append(out, p)
			continue
		}
		m.evaluate(p)
		out = append(out, p)
	}
	return out
}

// evaluate dà lo stato alla coppia.
func (m *model) evaluate(p *pair) {
	best := StNoControl
	var used []*evModel
	for _, mp := range p.req.maps {
		c := mp.c
		if !c.operational() || !c.applies(p.scope) {
			continue
		}
		pc := pairControl{c: c, coverage: mp.coverage}
		for _, ev := range c.evidence {
			if ev.valid(m.now) && (ev.Scope == tenantScope.id() || ev.Scope == p.scope) {
				pc.evidence = append(pc.evidence, ev)
			}
		}
		p.controls = append(p.controls, pc)
		st := StNoEvidence
		if len(pc.evidence) > 0 {
			st = StPartial
			if mp.coverage == "full" && (c.Effectiveness == "effective" || c.Effectiveness == "not_assessed") {
				st = StCovered
			}
		}
		if statusRank[st] < statusRank[best] {
			best = st
			used = pc.evidence
		} else if st == best && st != StNoControl {
			used = append(used, pc.evidence...)
		}
	}
	p.status = best
	if best == StCovered || best == StPartial {
		p.expiring = true
		for _, ev := range used {
			if ev.ValidUntil == nil || !ev.ValidUntil.Before(m.notice) {
				p.expiring = false
				break
			}
		}
	}
}

// ---------------------------------------------------------------------
// Viste

// Counts sono i conteggi delle coppie per stato.
type Counts struct {
	Applicable    int `json:"applicable"`
	Covered       int `json:"covered"`
	Partial       int `json:"partial"`
	NoEvidence    int `json:"no_evidence"`
	NoControl     int `json:"no_control"`
	NotApplicable int `json:"not_applicable"`
	Expiring      int `json:"expiring"`
	Percent       int `json:"percent"`
	// WeightedPercent: copertura pesata per criticità del perimetro (un'applicazione critica
	// pesa più di una a bassa criticità). Misura il rischio scoperto, non la dimensione del catalogo.
	WeightedPercent int `json:"weighted_percent"`

	wCovered, wApplicable int
}

func (c *Counts) add(p *pair) {
	switch p.status {
	case StNotApplicable:
		c.NotApplicable++
		return
	case StCovered:
		c.Covered++
	case StPartial:
		c.Partial++
	case StNoEvidence:
		c.NoEvidence++
	case StNoControl:
		c.NoControl++
	}
	c.Applicable++
	w := p.weight
	if w == 0 {
		w = defaultScopeWeight
	}
	c.wApplicable += w
	if p.status == StCovered {
		c.wCovered += w
	}
	if p.expiring {
		c.Expiring++
	}
}

func (c *Counts) finish() {
	if c.Applicable > 0 {
		c.Percent = c.Covered * 100 / c.Applicable
		if c.wApplicable > 0 {
			c.WeightedPercent = c.wCovered * 100 / c.wApplicable
		} else {
			// Conteggi non passati da add (per esempio costruiti a mano): senza pesi vale la copertura semplice.
			c.WeightedPercent = c.Percent
		}
	}
}

// Worst è lo stato peggiore tra quelli presenti.
func (c *Counts) Worst() string {
	switch {
	case c.NoControl > 0:
		return StNoControl
	case c.NoEvidence > 0:
		return StNoEvidence
	case c.Partial > 0:
		return StPartial
	case c.Covered > 0:
		return StCovered
	}
	return StNotApplicable
}

// FrameworkSummary è la riga di una normativa nel cruscotto.
type FrameworkSummary struct {
	Key                     string `json:"key"`
	Name                    string `json:"name"`
	Version                 string `json:"version"`
	Requirements            int    `json:"requirements"`
	Scopes                  int    `json:"scopes"`
	WithoutControl          int    `json:"without_control"`
	ControlsWithoutEvidence int    `json:"controls_without_evidence"`
	ExpiringEvidence        int    `json:"expiring_evidence"`
	Counts
}

// EvidenceRef è un'evidenza citata nel cruscotto e nel drill-down.
type EvidenceRef struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Kind        string     `json:"kind"`
	Status      string     `json:"status"` // valid | expiring | expired | draft | rejected | revoked
	ValidUntil  *time.Time `json:"valid_until"`
	ValidatedBy string     `json:"validated_by"`
	Derived     bool       `json:"derived"`
	Scope       Scope      `json:"scope"`
	Controls    []string   `json:"controls,omitempty"`
}

func (m *model) evRef(ev *evModel) EvidenceRef {
	st := ev.Status
	if st == "valid" {
		switch {
		case !ev.valid(m.now):
			st = "expired"
		case ev.ValidUntil != nil && ev.ValidUntil.Before(m.notice):
			st = "expiring"
		}
	}
	return EvidenceRef{ID: ev.ID, Key: ev.Key, Title: ev.Title, Kind: ev.Kind, Status: st, ValidUntil: ev.ValidUntil,
		ValidatedBy: ev.ValidatedBy, Derived: ev.Derived, Scope: m.scopes[ev.Scope]}
}

// ReqRef è un requisito citato nel cruscotto.
type ReqRef struct {
	ID        string `json:"id"`
	Framework string `json:"framework"`
	Ref       string `json:"ref"`
	Title     string `json:"title"`
	Scopes    int    `json:"scopes"`
}

// ControlRef è un controllo citato nel cruscotto.
type ControlRef struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Title    string  `json:"title"`
	Owner    string  `json:"owner"`
	Missing  []Scope `json:"missing"` // perimetri senza evidenza valida
	Expiring int     `json:"expiring"`
}

// ScopeSummary è un perimetro (applicazione, processo, entità legale) con le sue normative.
type ScopeSummary struct {
	Scope
	Frameworks []ScopeFramework `json:"frameworks"`
	Counts
	Worst string `json:"worst"`
}

// ScopeFramework è lo stato di una normativa in un perimetro.
type ScopeFramework struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Counts
	Worst string `json:"worst"`
}

// Dashboard è il cruscotto della conformità.
type Dashboard struct {
	Effective      int                `json:"effective_controls"`
	Unassessed     int                `json:"unassessed_controls"`
	GeneratedAt    time.Time          `json:"generated_at"`
	Frameworks     []FrameworkSummary `json:"frameworks"`
	Tenant         Counts             `json:"tenant"`
	Scopes         []ScopeSummary     `json:"scopes"`
	WithoutControl []ReqRef           `json:"without_control"`
	NoEvidence     []ControlRef       `json:"controls_without_evidence"`
	Expiring       []EvidenceRef      `json:"expiring"`
	Controls       int                `json:"controls"`
	ValidEvidence  int                `json:"valid_evidence"`
	Settings       *Settings          `json:"settings"`
	StatusNames    map[string]string  `json:"status_names"`
	CanEdit        bool               `json:"can_edit"`
}

// dashboardAcc raccoglie, durante il calcolo del cruscotto, gli accumuli che servono alle fasi successive.
type dashboardAcc struct {
	m             *model
	d             *Dashboard
	scopeSum      map[string]*ScopeSummary
	scopeFw       map[string]map[string]*ScopeFramework
	missingByCtrl map[string]map[string]bool
	expiringEv    map[string]*EvidenceRef
}

// fwTally tiene i conteggi di una sola normativa mentre se ne scorrono i requisiti.
type fwTally struct {
	scopes   map[string]bool
	ctrlNoEv map[string]bool
	fwExp    map[string]bool
}

// dashboardFor calcola il cruscotto (framework = solo quella normativa).
func (m *model) dashboardFor(framework string) *Dashboard {
	d := &Dashboard{GeneratedAt: m.now, Frameworks: []FrameworkSummary{}, Scopes: []ScopeSummary{}, WithoutControl: []ReqRef{},
		NoEvidence: []ControlRef{}, Expiring: []EvidenceRef{}, Settings: m.settings, StatusNames: StatusNames}
	a := &dashboardAcc{m: m, d: d, scopeSum: map[string]*ScopeSummary{}, scopeFw: map[string]map[string]*ScopeFramework{},
		missingByCtrl: map[string]map[string]bool{}, expiringEv: map[string]*EvidenceRef{}}
	for _, f := range m.fws {
		if framework != "" && f.Key != framework {
			continue
		}
		d.Frameworks = append(d.Frameworks, a.summarizeFramework(f))
	}
	d.Tenant.finish()
	a.collectScopes()
	a.collectControls(framework)
	for _, er := range a.expiringEv {
		d.Expiring = append(d.Expiring, *er)
	}
	sort.Slice(d.Expiring, func(i, j int) bool { return d.Expiring[i].ValidUntil.Before(*d.Expiring[j].ValidUntil) })
	return d
}

// summarizeFramework conta requisiti, perimetri ed evidenze di una normativa e aggiorna gli accumuli del cruscotto.
func (a *dashboardAcc) summarizeFramework(f *fwModel) FrameworkSummary {
	fs := FrameworkSummary{Key: f.Key, Name: f.Name, Version: f.Version}
	t := &fwTally{scopes: map[string]bool{}, ctrlNoEv: map[string]bool{}, fwExp: map[string]bool{}}
	for _, r := range f.reqs {
		if !r.Assessable {
			continue
		}
		fs.Requirements++
		noCtrl := 0
		for _, p := range a.m.pairs(r) {
			noCtrl += a.countPair(f, p, &fs, t)
		}
		if noCtrl > 0 {
			fs.WithoutControl++
			a.d.WithoutControl = append(a.d.WithoutControl, ReqRef{ID: r.ID, Framework: f.Key, Ref: r.Ref, Title: r.Title, Scopes: noCtrl})
		}
	}
	fs.Scopes = len(t.scopes)
	fs.ControlsWithoutEvidence = len(t.ctrlNoEv)
	fs.ExpiringEvidence = len(t.fwExp)
	fs.Counts.finish()
	return fs
}

// countPair somma un legame requisito-perimetro e restituisce 1 se è senza controllo, 0 altrimenti.
func (a *dashboardAcc) countPair(f *fwModel, p *pair, fs *FrameworkSummary, t *fwTally) int {
	fs.Counts.add(p)
	a.d.Tenant.add(p)
	if p.status == StNotApplicable {
		return 0
	}
	t.scopes[p.scope] = true
	noCtrl := 0
	if p.status == StNoControl {
		noCtrl = 1
	}
	a.noteControlEvidence(p, t)
	if p.scope == tenantScope.id() {
		return noCtrl
	}
	ss := a.scopeSum[p.scope]
	if ss == nil {
		ss = &ScopeSummary{Scope: a.m.scopes[p.scope]}
		a.scopeSum[p.scope] = ss
		a.scopeFw[p.scope] = map[string]*ScopeFramework{}
	}
	ss.Counts.add(p)
	sf := a.scopeFw[p.scope][f.Key]
	if sf == nil {
		sf = &ScopeFramework{Key: f.Key, Name: f.Name}
		a.scopeFw[p.scope][f.Key] = sf
	}
	sf.Counts.add(p)
	return noCtrl
}

// noteControlEvidence segna i controlli senza evidenza e le evidenze in scadenza di un legame.
func (a *dashboardAcc) noteControlEvidence(p *pair, t *fwTally) {
	for _, pc := range p.controls {
		if len(pc.evidence) == 0 {
			t.ctrlNoEv[pc.c.ID] = true
			if a.missingByCtrl[pc.c.ID] == nil {
				a.missingByCtrl[pc.c.ID] = map[string]bool{}
			}
			a.missingByCtrl[pc.c.ID][p.scope] = true
		}
		for _, ev := range pc.evidence {
			if ev.ValidUntil != nil && ev.ValidUntil.Before(a.m.notice) {
				t.fwExp[ev.ID] = true
				if a.expiringEv[ev.ID] == nil {
					ref := a.m.evRef(ev)
					a.expiringEv[ev.ID] = &ref
				}
				if er := a.expiringEv[ev.ID]; !containsStr(er.Controls, pc.c.Key) {
					er.Controls = append(er.Controls, pc.c.Key)
				}
			}
		}
	}
}

// collectScopes trasforma gli accumuli per perimetro nell'elenco ordinato del cruscotto.
func (a *dashboardAcc) collectScopes() {
	d := a.d
	for sid, ss := range a.scopeSum {
		ss.Frameworks = []ScopeFramework{}
		for _, f := range a.m.fws {
			if sf := a.scopeFw[sid][f.Key]; sf != nil {
				sf.Counts.finish()
				sf.Worst = sf.Counts.Worst()
				ss.Frameworks = append(ss.Frameworks, *sf)
			}
		}
		ss.Counts.finish()
		ss.Worst = ss.Counts.Worst()
		d.Scopes = append(d.Scopes, *ss)
	}
	sort.Slice(d.Scopes, func(i, j int) bool {
		if d.Scopes[i].Kind != d.Scopes[j].Kind {
			return d.Scopes[i].Kind < d.Scopes[j].Kind
		}
		return d.Scopes[i].Key < d.Scopes[j].Key
	})
}

// collectControls conta i controlli operativi e le evidenze valide (solo a livello di organizzazione) ed elenca quelli senza evidenza.
func (a *dashboardAcc) collectControls(framework string) {
	d, m := a.d, a.m
	for _, c := range m.ctrlOrder {
		if !c.operational() {
			continue
		}
		if framework == "" {
			d.Controls++
			switch c.Effectiveness {
			case "effective":
				d.Effective++
			case "not_assessed":
				d.Unassessed++
			}
		}
		if miss := a.missingByCtrl[c.ID]; len(miss) > 0 {
			cr := ControlRef{ID: c.ID, Key: c.Key, Title: c.Title, Owner: c.Owner, Missing: []Scope{}}
			for sid := range miss {
				cr.Missing = append(cr.Missing, m.scopes[sid])
			}
			sort.Slice(cr.Missing, func(i, j int) bool { return cr.Missing[i].Key < cr.Missing[j].Key })
			d.NoEvidence = append(d.NoEvidence, cr)
		}
		if framework == "" {
			for _, ev := range c.evidence {
				if ev.valid(m.now) {
					d.ValidEvidence++
				}
			}
		}
	}
}

func containsStr(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// Dashboard calcola il cruscotto della conformità.
func (s *Service) Dashboard(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Dashboard, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	m, err := s.loadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	d := m.dashboardFor("")
	d.CanEdit = actor.Has(PermAdmin)
	return d, nil
}

// ---------------------------------------------------------------------
// Drill-down

// PairView è un requisito in un perimetro, con i controlli e le evidenze.
type PairView struct {
	Scope    Scope             `json:"scope"`
	Status   string            `json:"status"`
	Source   string            `json:"source"`
	Note     string            `json:"note,omitempty"`
	Expiring bool              `json:"expiring"`
	Controls []PairControlView `json:"controls"`
}

// PairControlView è un controllo che lavora su una coppia.
type PairControlView struct {
	ID            string        `json:"id"`
	Key           string        `json:"key"`
	Title         string        `json:"title"`
	Coverage      string        `json:"coverage"`
	Effectiveness string        `json:"effectiveness"`
	Evidence      []EvidenceRef `json:"evidence"`
}

func (m *model) pairView(p *pair) PairView {
	pv := PairView{Scope: m.scopes[p.scope], Status: p.status, Source: p.source, Note: p.note, Expiring: p.expiring, Controls: []PairControlView{}}
	for _, pc := range p.controls {
		v := PairControlView{ID: pc.c.ID, Key: pc.c.Key, Title: pc.c.Title, Coverage: pc.coverage, Effectiveness: pc.c.Effectiveness, Evidence: []EvidenceRef{}}
		for _, ev := range pc.evidence {
			v.Evidence = append(v.Evidence, m.evRef(ev))
		}
		pv.Controls = append(pv.Controls, v)
	}
	return pv
}

// CoverageItem è una voce del catalogo con la sua copertura.
type CoverageItem struct {
	ID         string     `json:"id"`
	Ref        string     `json:"ref"`
	Parent     string     `json:"parent"`
	Kind       string     `json:"kind"`
	Title      string     `json:"title"`
	Summary    string     `json:"summary"`
	Assessable bool       `json:"assessable"`
	Status     string     `json:"status"`
	Counts     Counts     `json:"counts"`
	Controls   int        `json:"controls"`
	Pairs      []PairView `json:"pairs,omitempty"`
}

// FrameworkCoverage è il drill-down di una normativa.
type FrameworkCoverage struct {
	Framework   *FrameworkSummary `json:"framework"`
	Enabled     bool              `json:"enabled"`
	Items       []CoverageItem    `json:"items"`
	Dashboard   *Dashboard        `json:"dashboard"`
	StatusNames map[string]string `json:"status_names"`
}

func (m *model) itemOf(r *reqModel, withPairs bool) CoverageItem {
	it := CoverageItem{ID: r.ID, Ref: r.Ref, Parent: r.Parent, Kind: r.Kind, Title: r.Title, Summary: r.Summary, Assessable: r.Assessable}
	ctrls := map[string]bool{}
	for _, mp := range r.maps {
		ctrls[mp.c.ID] = true
	}
	it.Controls = len(ctrls)
	for _, p := range m.pairs(r) {
		it.Counts.add(p)
		if withPairs {
			it.Pairs = append(it.Pairs, m.pairView(p))
		}
	}
	it.Counts.finish()
	it.Status = it.Counts.Worst()
	if !r.Assessable {
		it.Status = ""
	}
	return it
}

// FrameworkCoverage restituisce la copertura di una normativa voce per voce, con le coppie.
func (s *Service) FrameworkCoverage(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*FrameworkCoverage, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	m, err := s.loadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, f := range m.fws {
		if f.Key != key {
			continue
		}
		d := m.dashboardFor(key)
		out := &FrameworkCoverage{Enabled: true, Items: []CoverageItem{}, Dashboard: d, StatusNames: StatusNames}
		if len(d.Frameworks) > 0 {
			out.Framework = &d.Frameworks[0]
		}
		// I totali dei capi e degli articoli con figli sommano le voci sotto.
		items := make([]CoverageItem, 0, len(f.reqs))
		idx := map[string]int{}
		for _, r := range f.reqs {
			idx[r.Ref] = len(items)
			items = append(items, m.itemOf(r, true))
		}
		for i := len(items) - 1; i >= 0; i-- {
			it := items[i]
			if it.Parent == "" {
				continue
			}
			if pi, ok := idx[it.Parent]; ok {
				pc := &items[pi].Counts
				pc.Applicable += it.Counts.Applicable
				pc.Covered += it.Counts.Covered
				pc.Partial += it.Counts.Partial
				pc.NoEvidence += it.Counts.NoEvidence
				pc.NoControl += it.Counts.NoControl
				pc.NotApplicable += it.Counts.NotApplicable
				pc.Expiring += it.Counts.Expiring
				pc.wApplicable += it.Counts.wApplicable
				pc.wCovered += it.Counts.wCovered
			}
		}
		for i := range items {
			if !items[i].Assessable {
				items[i].Counts.finish()
				items[i].Status = items[i].Counts.Worst()
			}
		}
		out.Items = items
		return out, nil
	}
	// Normativa non abilitata: le voci senza copertura.
	fw, err := s.Framework(ctx, tx, actor, key, false)
	if err != nil {
		return nil, err
	}
	out := &FrameworkCoverage{Items: []CoverageItem{}, StatusNames: StatusNames,
		Framework: &FrameworkSummary{Key: fw.Key, Name: fw.Name}}
	if fw.Current != nil {
		out.Framework.Version = fw.Current.Version
	}
	for _, it := range fw.Items {
		out.Items = append(out.Items, CoverageItem{ID: it.ID, Ref: it.Ref, Parent: it.Parent, Kind: it.Kind, Title: it.Title,
			Summary: it.Summary, Assessable: it.Assessable})
	}
	return out, nil
}
