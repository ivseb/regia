package continuity

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/continuity/internal/continuitysql"
)

// Il modello della continuità si carica tutto in poche query e si calcola in memoria: le
// incoerenze dipendono da capability, BIA, applicazioni, dipendenze, contratti, piani e test
// insieme, e cambiano appena cambia uno di questi. Niente viene salvato: si ricalcola a ogni lettura.

// Ref è un elemento citato.
type Ref struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

type appN struct {
	Ref
	TeamID   *string
	Team     *string
	RTO, RPO *int
	Critical bool
	Caps     []string // capability supportate direttamente
}

type capN struct {
	Ref
	Code   *string
	Parent *string
}

type approvedV struct {
	Version  int
	At       time.Time
	By       *string
	Critical bool
	MTPD     *int
	RTO, RPO *int
}

type biaN struct {
	Ref
	State, StateCat string
	CapID           string
	Critical        *bool
	MTPD, RTO, RPO  *int
	Approved        *approvedV
	CreatedAt       time.Time
}

type provN struct {
	Ref
	RTO, RPO *int // peggiore fra i contratti attivi
}

type planN struct {
	Page            Ref
	Target          string
	ApprovedVersion *int
}

type testN struct {
	Ref
	State, StateCat string
	Type            string
	Subject         string
	Planned         *time.Time
	Executed        *time.Time
	Outcome         *string
	RTOm, RPOm      *int
}

func (t *testN) done() bool {
	return t.Outcome != nil && t.Executed != nil && t.StateCat != "cancelled"
}

type model struct {
	cfg      *Config
	now      time.Time
	apps     map[string]*appN
	appOrder []string
	caps     map[string]*capN
	capOrder []string
	bias     map[string]*biaN // per capability: la BIA non archiviata più recente
	provs    map[string]*provN
	deps     map[string][]string // applicazione → applicazioni da cui dipende direttamente
	provided map[string][]string // applicazione → fornitori
	plans    map[string][]planN  // oggetto → piani
	tests    map[string][]*testN // oggetto → test, dal più recente
	testByID map[string]*testN
}

func loadModel(ctx context.Context, tx pgx.Tx, now time.Time) (*model, error) {
	cfg, _, err := loadConfig(ctx, tx)
	if err != nil {
		return nil, err
	}
	m := &model{cfg: cfg, now: now, apps: map[string]*appN{}, caps: map[string]*capN{}, bias: map[string]*biaN{}, provs: map[string]*provN{},
		deps: map[string][]string{}, provided: map[string][]string{}, plans: map[string][]planN{}, tests: map[string][]*testN{}, testByID: map[string]*testN{}}
	q := continuitysql.New(tx)
	for _, load := range []func(context.Context, *continuitysql.Queries) error{m.loadApps, m.loadCaps, m.loadLinks, m.loadProviders, m.loadBIAs, m.loadPlans, m.loadTests} {
		if err := load(ctx, q); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// loadApps legge le applicazioni in vita (non dismesse).
func (m *model) loadApps(ctx context.Context, q *continuitysql.Queries) error {
	rows, err := q.ModelApplications(ctx, AppType)
	if err != nil {
		return err
	}
	for _, r := range rows {
		a := &appN{Ref: Ref{ID: r.ID, Key: r.Ref, Title: r.Title}, TeamID: r.OwnerTeamID, Team: r.TeamName, RTO: r.RtoMinutes, RPO: intOf(r.RpoMinutes),
			Critical: r.SupportsCriticalFunction}
		m.apps[a.ID] = a
		m.appOrder = append(m.appOrder, a.ID)
	}
	return nil
}

// loadCaps legge le capability non dismesse.
func (m *model) loadCaps(ctx context.Context, q *continuitysql.Queries) error {
	rows, err := q.ModelCapabilities(ctx, CapabilityType)
	if err != nil {
		return err
	}
	for _, r := range rows {
		c := &capN{Ref: Ref{ID: r.ID, Key: r.Ref, Title: r.Title}, Code: r.Code, Parent: r.ParentID}
		m.caps[c.ID] = c
		m.capOrder = append(m.capOrder, c.ID)
	}
	return nil
}

// loadLinks legge le relazioni: applicazione → capability, dipendenze dirette e fornitori.
func (m *model) loadLinks(ctx context.Context, q *continuitysql.Queries) error {
	supports, err := q.ModelRelations(ctx, RelSupports)
	if err != nil {
		return err
	}
	for _, r := range supports {
		if app, ok := m.apps[r.SourceID]; ok {
			if _, ok := m.caps[r.TargetID]; ok {
				app.Caps = append(app.Caps, r.TargetID)
			}
		}
	}
	edges, err := q.ModelDependencyEdges(ctx)
	if err != nil {
		return err
	}
	for _, e := range edges {
		if _, ok := m.apps[e.Dependent]; ok && e.Dependent != e.Dependency {
			if _, ok := m.apps[e.Dependency]; ok {
				m.deps[e.Dependent] = append(m.deps[e.Dependent], e.Dependency)
			}
		}
	}
	return nil
}

// loadProviders legge i fornitori con l'impegno peggiore fra i contratti attivi e i loro legami con le applicazioni.
func (m *model) loadProviders(ctx context.Context, q *continuitysql.Queries) error {
	rows, err := q.ModelProviders(ctx, continuitysql.ModelProvidersParams{TypeKey: ProviderType, Today: today(m.now)})
	if err != nil {
		return err
	}
	for _, r := range rows {
		p := &provN{Ref: Ref{ID: r.ID, Key: r.Ref, Title: r.Title}, RTO: intOf(r.RtoMinutes), RPO: intOf(r.RpoMinutes)}
		m.provs[p.ID] = p
	}
	provided, err := q.ModelRelations(ctx, RelProvided)
	if err != nil {
		return err
	}
	for _, r := range provided {
		if _, ok := m.apps[r.SourceID]; ok {
			if _, ok := m.provs[r.TargetID]; ok {
				m.provided[r.SourceID] = append(m.provided[r.SourceID], r.TargetID)
			}
		}
	}
	return nil
}

// loadBIAs legge le BIA con l'ultima versione approvata.
func (m *model) loadBIAs(ctx context.Context, q *continuitysql.Queries) error {
	rows, err := q.ModelBIAs(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		bn := &biaN{Ref: Ref{ID: r.ID, Key: r.Ref, Title: r.Title}, State: r.State, StateCat: r.StateCategory, CapID: r.CapabilityID, Critical: r.Critical,
			MTPD: intOf(r.MtpdMinutes), RTO: intOf(r.RtoMinutes), RPO: intOf(r.RpoMinutes), CreatedAt: r.CreatedAt}
		if r.ApprovedVersion != nil {
			bn.Approved = &approvedV{Version: int(*r.ApprovedVersion), At: *r.ApprovedAt, By: r.ApprovedBy, Critical: r.ApprovedCritical != nil && *r.ApprovedCritical,
				MTPD: intOf(r.ApprovedMtpd), RTO: intOf(r.ApprovedRto), RPO: intOf(r.ApprovedRpo)}
		}
		m.bias[bn.CapID] = bn // l'ordine per data lascia la più recente
	}
	return nil
}

// loadPlans legge i piani di continuità.
func (m *model) loadPlans(ctx context.Context, q *continuitysql.Queries) error {
	rows, err := q.ModelPlans(ctx, RelPlanFor)
	if err != nil {
		return err
	}
	for _, r := range rows {
		p := planN{Page: Ref{ID: r.ID, Key: r.Ref, Title: r.Title}, Target: r.TargetID, ApprovedVersion: intOf(r.ApprovedVersion)}
		m.plans[p.Target] = append(m.plans[p.Target], p)
	}
	return nil
}

// loadTests legge i test di resilienza, dal più recente.
func (m *model) loadTests(ctx context.Context, q *continuitysql.Queries) error {
	rows, err := q.ModelTests(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		t := &testN{Ref: Ref{ID: r.ID, Key: r.Ref, Title: r.Title}, State: r.State, StateCat: r.StateCategory, Type: r.TestType, Subject: r.SubjectID,
			Planned: r.PlannedOn, Executed: r.ExecutedOn, Outcome: r.Outcome, RTOm: intOf(r.RtoMeasuredMinutes), RPOm: intOf(r.RpoMeasuredMinutes)}
		m.tests[t.Subject] = append(m.tests[t.Subject], t)
		m.testByID[t.ID] = t
	}
	return nil
}

// ancestors restituisce la capability e quelle che la contengono (senza cicli).
func (m *model) ancestors(id string) []string {
	out := []string{}
	seen := map[string]bool{}
	for cur := id; cur != "" && !seen[cur]; {
		c, ok := m.caps[cur]
		if !ok {
			break
		}
		seen[cur] = true
		out = append(out, cur)
		if c.Parent == nil {
			break
		}
		cur = *c.Parent
	}
	return out
}

// requirement è il richiesto di un'applicazione, dalle BIA approvate delle sue capability.
type requirement struct {
	RTO, RPO *int
	Source   *biaN // BIA con l'RTO più stringente
	Critical bool
	Caps     []string // capability coinvolte (con quelle che le contengono)
}

func minPtr(a, b *int) *int {
	if a == nil {
		return b
	}
	if b == nil || *a <= *b {
		return a
	}
	return b
}

func (m *model) required(app *appN) requirement {
	r := requirement{}
	seen := map[string]bool{}
	for _, c := range app.Caps {
		for _, id := range m.ancestors(c) {
			if seen[id] {
				continue
			}
			seen[id] = true
			r.Caps = append(r.Caps, id)
			bn, ok := m.bias[id]
			if !ok || bn.Approved == nil {
				continue
			}
			v := bn.Approved
			if v.RTO != nil && (r.RTO == nil || *v.RTO < *r.RTO) {
				r.RTO, r.Source = v.RTO, bn
			}
			r.RPO = minPtr(r.RPO, v.RPO)
			r.Critical = r.Critical || v.Critical
		}
	}
	return r
}

// appsOfCap sono le applicazioni che supportano la capability o una che contiene.
func (m *model) appsOfCap(capID string) []*appN {
	out := []*appN{}
	for _, id := range m.appOrder {
		a := m.apps[id]
		for _, c := range a.Caps {
			if containsStr(m.ancestors(c), capID) {
				out = append(out, a)
				break
			}
		}
	}
	return out
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// approvedPlan dice se uno degli oggetti ha un piano approvato.
func (m *model) approvedPlan(ids ...string) bool {
	for _, id := range ids {
		for _, p := range m.plans[id] {
			if p.ApprovedVersion != nil {
				return true
			}
		}
	}
	return false
}

// lastDone è l'ultimo test eseguito fra quelli degli oggetti.
func (m *model) lastDone(ids ...string) *testN {
	var best *testN
	for _, id := range ids {
		for _, t := range m.tests[id] {
			if t.done() && (best == nil || t.Executed.After(*best.Executed)) {
				best = t
			}
		}
	}
	return best
}

func (m *model) daysSince(t time.Time) int {
	return int(today(m.now).Sub(t.UTC().Truncate(24*time.Hour)).Hours() / 24)
}

// effective è l'RTO con cui si confrontano le dipendenze: il dichiarato, o il richiesto se manca.
func effective(app *appN, r requirement) *int {
	if app.RTO != nil {
		return app.RTO
	}
	return r.RTO
}

func sortIssues(list []Issue) {
	rank := map[string]int{"high": 0, "medium": 1}
	sort.SliceStable(list, func(i, j int) bool { return rank[list[i].Severity] < rank[list[j].Severity] })
}
