package incidents

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/modules/risk/providers"
)

// Vista di crisi dell'incidente: lo stesso incidente della
// pagina, ma con ciò che serve a chi lo gestisce a colpo d'occhio: la prossima azione, l'impatto
// sulle applicazioni (ultimo rilascio, vulnerabilità aperte, rischi), i fornitori coinvolti, una
// cronologia unica con le scadenze future e la bozza della notifica con i campi che mancano.

// StaleUpdateHours: oltre queste ore senza un aggiornamento, un incidente aperto chiede il prossimo.
const StaleUpdateHours = 4

// suspectHoursBefore: un rilascio in produzione fino a queste ore prima della rilevazione è sospetto.
const suspectHoursBefore = 24

// CrisisRelease è l'ultimo rilascio di un'applicazione.
type CrisisRelease struct {
	Version     string    `json:"version"`
	Service     string    `json:"service"`
	Environment string    `json:"environment"`
	Production  bool      `json:"production"`
	At          time.Time `json:"at"`
	// Suspect: in produzione nelle ore che precedono la rilevazione.
	Suspect bool `json:"suspect"`
}

// CrisisVulns conta le vulnerabilità aperte dell'applicazione.
type CrisisVulns struct {
	Open     int `json:"open"`
	Overdue  int `json:"overdue"`
	Critical int `json:"critical"`
}

// CrisisApp è un'applicazione colpita.
type CrisisApp struct {
	Ref            core.Ref       `json:"ref"`
	Criticality    *string        `json:"criticality"`
	RTOMinutes     *int           `json:"rto_minutes"`
	Team           *string        `json:"team"`
	LastRelease    *CrisisRelease `json:"last_release"`
	Vulns          CrisisVulns    `json:"vulns"`
	Risks          []core.Ref     `json:"risks"`
	OtherIncidents []core.Ref     `json:"other_incidents"`
	Runbooks       []core.Ref     `json:"runbooks"`
	Dependents     []core.Ref     `json:"dependents"`
}

// CrisisProvider è un fornitore coinvolto: causa dell'incidente o fornitore di un'applicazione colpita.
type CrisisProvider struct {
	Ref          core.Ref `json:"ref"`
	Cause        bool     `json:"cause"`
	Critical     bool     `json:"critical"`
	NextEnd      *string  `json:"next_end"`
	Applications []string `json:"applications"`
}

// NextAction è il prossimo passo suggerito. Kind: classify, notify, contain, update, resolve,
// close, postmortem, none.
type NextAction struct {
	Kind         string     `json:"kind"`
	DueAt        *time.Time `json:"due_at"`
	Notification string     `json:"notification,omitempty"`
}

// TimelineItem è una riga della cronologia unica. Kind: un tipo di evento dell'incidente, oppure
// release, cve, deadline.
type TimelineItem struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Title  string    `json:"title"`
	Detail string    `json:"detail"`
	Ref    string    `json:"ref,omitempty"`
	Future bool      `json:"future"`
	System bool      `json:"system"`
	By     *string   `json:"by"`
}

// DraftField è un campo della bozza della notifica. Kind: text, date, number, minutes, money, list.
type DraftField struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Value    string `json:"value"`
	Missing  bool   `json:"missing"`
	Required bool   `json:"required"`
}

// CrisisDraft è la bozza precompilata della prossima notifica normativa.
type CrisisDraft struct {
	Notification *Notification `json:"notification"`
	Fields       []DraftField  `json:"fields"`
	// Missing: quanti campi obbligatori mancano.
	Missing int `json:"missing"`
}

// CrisisView è la risposta della vista di crisi.
type CrisisView struct {
	Incident       *IncidentView    `json:"incident"`
	Next           NextAction       `json:"next"`
	Applications   []CrisisApp      `json:"applications"`
	Providers      []CrisisProvider `json:"providers"`
	Timeline       []TimelineItem   `json:"timeline"`
	Decisions      []Event          `json:"decisions"`
	Communications []Event          `json:"communications"`
	Draft          CrisisDraft      `json:"draft"`
	// StaleHours: ore dall'ultimo aggiornamento (0 se non c'è stato nessuno).
	StaleHours int `json:"stale_hours"`
}

func isClosed(cat string) bool { return cat == "done" || cat == "cancelled" }

// Crisis compone la vista di crisi di un incidente.
func (s *Service) Crisis(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*CrisisView, error) {
	iv, err := s.IncidentView(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	now := s.NowUTC()
	v := &CrisisView{Incident: iv, Applications: []CrisisApp{}, Providers: []CrisisProvider{}, Timeline: []TimelineItem{}, Decisions: []Event{}, Communications: []Event{}}
	pv := &crisisProviders{byID: map[string]*CrisisProvider{}}
	if iv.CauseProvider != nil {
		pv.add(*iv.CauseProvider, true, "")
	}
	for _, imp := range iv.Impacted {
		if imp.Type != core.AppType {
			continue
		}
		a, err := s.crisisApp(ctx, tx, actor, iv, imp, now, pv)
		if err != nil {
			return nil, err
		}
		v.Applications = append(v.Applications, a)
	}
	if v.Providers, err = pv.collect(ctx, tx, v.Providers); err != nil {
		return nil, err
	}

	for _, e := range iv.Events {
		switch e.Kind {
		case "decision":
			v.Decisions = append(v.Decisions, e)
		case "communication":
			v.Communications = append(v.Communications, e)
		}
	}
	slices.Reverse(v.Decisions)
	slices.Reverse(v.Communications)
	if last := lastUpdate(iv.Events); last != nil {
		v.StaleHours = int(now.Sub(*last).Hours())
	}
	if v.Timeline, err = s.crisisTimeline(ctx, tx, iv, v.Applications, now); err != nil {
		return nil, err
	}
	v.Next = nextAction(iv, v.StaleHours, now)
	v.Draft = buildDraft(iv, v.Applications, v.Next)
	return v, nil
}

// crisisProviders raccoglie i fornitori coinvolti, una sola volta e nell'ordine in cui compaiono.
type crisisProviders struct {
	byID  map[string]*CrisisProvider
	order []string
}

// add registra un fornitore (causa o servito a un'applicazione) senza duplicarlo.
func (p *crisisProviders) add(r core.Ref, cause bool, app string) {
	cp, ok := p.byID[r.ID]
	if !ok {
		cp = &CrisisProvider{Ref: r, Applications: []string{}}
		p.byID[r.ID] = cp
		p.order = append(p.order, r.ID)
	}
	cp.Cause = cp.Cause || cause
	if app != "" && !slices.Contains(cp.Applications, app) {
		cp.Applications = append(cp.Applications, app)
	}
}

// collect aggiunge a out i fornitori con le statistiche di contratto.
func (p *crisisProviders) collect(ctx context.Context, tx pgx.Tx, out []CrisisProvider) ([]CrisisProvider, error) {
	for _, id := range p.order {
		cp := p.byID[id]
		st, err := providers.StatsOf(ctx, tx, cp.Ref.ID)
		if err != nil && err != engine.ErrNotFound {
			return out, err
		}
		cp.Critical = st.Critical()
		cp.NextEnd = core.DateStr(st.NextEnd)
		out = append(out, *cp)
	}
	return out, nil
}

// openRisks tiene i rischi non ancora chiusi.
func openRisks(risks []core.Ref) []core.Ref {
	var out []core.Ref
	for _, r := range risks {
		if r.Type == core.RiskType && !isClosed(r.StateCat) {
			out = append(out, r)
		}
	}
	return out
}

// openOthers tiene gli altri incidenti non chiusi che toccano la stessa applicazione.
func openOthers(others []core.Ref, selfID string) []core.Ref {
	var out []core.Ref
	for _, o := range others {
		if o.ID != selfID && !isClosed(o.StateCat) {
			out = append(out, o)
		}
	}
	return out
}

// crisisApp compone la scheda di un'applicazione colpita e registra i suoi fornitori.
func (s *Service) crisisApp(ctx context.Context, tx pgx.Tx, actor engine.Actor, iv *IncidentView, imp core.Ref, now time.Time, pv *crisisProviders) (CrisisApp, error) {
	a := CrisisApp{Ref: imp, Risks: []core.Ref{}, OtherIncidents: []core.Ref{}, Runbooks: []core.Ref{}, Dependents: []core.Ref{}}
	q := incidentsql.New(tx)
	facts, err := q.ApplicationFacts(ctx, imp.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return a, err
	}
	a.Criticality, a.RTOMinutes, a.Team = facts.Criticality, facts.RtoMinutes, facts.Team
	last, err := q.LastRelease(ctx, incidentsql.LastReleaseParams{ApplicationID: &imp.ID, Now: now})
	if err == nil {
		rel := CrisisRelease{Version: last.Version, Service: last.Service, Environment: last.Environment, Production: last.Production, At: last.At}
		rel.Suspect = rel.Production && !rel.At.After(iv.DetectedAt.Add(time.Hour)) && rel.At.After(iv.DetectedAt.Add(-suspectHoursBefore*time.Hour))
		a.LastRelease = &rel
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return a, err
	}
	vulns, err := q.OpenFindingCounts(ctx, incidentsql.OpenFindingCountsParams{ApplicationID: &imp.ID, Now: &now})
	if err != nil {
		return a, err
	}
	a.Vulns = CrisisVulns{Open: int(vulns.Open), Overdue: int(vulns.Overdue), Critical: int(vulns.Critical)}
	risks, err := core.TargetsOf(ctx, tx, core.RelRiskOf, imp.ID, false)
	if err != nil {
		return a, err
	}
	a.Risks = append(a.Risks, openRisks(risks)...)
	others, err := core.TargetsOf(ctx, tx, core.RelImpacts, imp.ID, false)
	if err != nil {
		return a, err
	}
	a.OtherIncidents = append(a.OtherIncidents, openOthers(others, iv.Element.ID)...)
	if a.Runbooks, err = s.documentsOf(ctx, tx, actor, imp.ID); err != nil {
		return a, err
	}
	if a.Dependents, err = dependentsOf(ctx, tx, imp.ID); err != nil {
		return a, err
	}
	provs, err := core.TargetsOf(ctx, tx, core.RelProvidedBy, imp.ID, true)
	if err != nil {
		return a, err
	}
	for _, p := range provs {
		pv.add(p, iv.CauseProvider != nil && iv.CauseProvider.ID == p.ID, imp.Key)
	}
	return a, nil
}

func lastUpdate(events []Event) *time.Time {
	var last *time.Time
	for _, e := range events {
		if e.System || e.Kind == "detected" {
			continue
		}
		t := e.At
		if last == nil || t.After(*last) {
			last = &t
		}
	}
	return last
}

// documentsOf: i documenti dell'applicazione che chi guarda può leggere (una pagina di uno spazio riservato, o una
// riservata, non si nomina), al massimo quattro, prima quelli che servono in emergenza.
func (s *Service) documentsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID string) ([]core.Ref, error) {
	rows, err := incidentsql.New(tx).ApplicationDocuments(ctx, appID)
	if err != nil {
		return nil, err
	}
	out := []core.Ref{}
	for _, row := range rows {
		d := core.Ref(row)
		ok, err := s.Eng.CanRead(ctx, tx, actor, d.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, d)
		}
		if len(out) == 4 {
			break
		}
	}
	return out, nil
}

// dependentsOf: applicazioni che dipendono direttamente da questa, secondo il verso dei tipi di dipendenza.
func dependentsOf(ctx context.Context, tx pgx.Tx, appID string) ([]core.Ref, error) {
	rows, err := incidentsql.New(tx).ApplicationDependents(ctx, appID)
	if err != nil {
		return nil, err
	}
	out := make([]core.Ref, 0, len(rows))
	for _, r := range rows {
		out = append(out, core.Ref(r))
	}
	return out, nil
}

func (s *Service) crisisTimeline(ctx context.Context, tx pgx.Tx, iv *IncidentView, apps []CrisisApp, now time.Time) ([]TimelineItem, error) {
	out := []TimelineItem{}
	for _, e := range iv.Events {
		out = append(out, TimelineItem{At: e.At, Kind: e.Kind, Detail: e.Text, System: e.System, By: e.CreatedBy})
	}
	ids := make([]string, 0, len(apps))
	for _, a := range apps {
		ids = append(ids, a.Ref.ID)
	}
	if len(ids) > 0 {
		q := incidentsql.New(tx)
		releases, err := q.ReleaseTimeline(ctx, incidentsql.ReleaseTimelineParams{ApplicationIds: ids, FromAt: iv.DetectedAt.Add(-72 * time.Hour), ToAt: now})
		if err != nil {
			return nil, err
		}
		for _, r := range releases {
			out = append(out, TimelineItem{At: r.At, Kind: "release", Title: r.Title, Ref: r.Ref, Detail: r.Version + " · " + r.Environment, System: true})
		}
		findings, err := q.FindingTimeline(ctx, incidentsql.FindingTimelineParams{ApplicationIds: ids, FromAt: iv.DetectedAt.Add(-7 * 24 * time.Hour), ToAt: now})
		if err != nil {
			return nil, err
		}
		for _, f := range findings {
			out = append(out, TimelineItem{At: f.At, Kind: "cve", Title: f.Title, Ref: f.Ref, Detail: f.Severity + " · " + f.Application, System: true})
		}
	}
	for _, n := range iv.Notifications {
		if (n.Status == "pending" || n.Status == "draft") && n.DueAt != nil {
			out = append(out, TimelineItem{At: *n.DueAt, Kind: "deadline", Title: n.StageName, Detail: n.SchemeName, Ref: n.ID, Future: n.DueAt.After(now)})
		}
	}
	slices.SortStableFunc(out, func(a, b TimelineItem) int { return a.At.Compare(b.At) })
	return out, nil
}

// nextAction sceglie il passo successivo: prima classificare, poi la notifica in scadenza, poi
// contenere, aggiornare, risolvere, chiudere e il postmortem.
func nextAction(iv *IncidentView, staleHours int, now time.Time) NextAction {
	closed := isClosed(iv.Element.StateCategory)
	if closed {
		if iv.Postmortem == nil {
			return NextAction{Kind: "postmortem"}
		}
		return NextAction{Kind: "none"}
	}
	if iv.ClassifiedAt == nil {
		return NextAction{Kind: "classify"}
	}
	var next *Notification
	for i := range iv.Notifications {
		n := &iv.Notifications[i]
		if (n.Status == "pending" || n.Status == "draft") && n.DueAt != nil && (next == nil || n.DueAt.Before(*next.DueAt)) {
			next = n
		}
	}
	if next != nil {
		return NextAction{Kind: "notify", DueAt: next.DueAt, Notification: next.ID}
	}
	if iv.ResolvedAt != nil {
		return NextAction{Kind: "close"}
	}
	if iv.ContainedAt == nil {
		return NextAction{Kind: "contain"}
	}
	if staleHours >= StaleUpdateHours {
		return NextAction{Kind: "update"}
	}
	return NextAction{Kind: "resolve"}
}

func buildDraft(iv *IncidentView, apps []CrisisApp, next NextAction) CrisisDraft {
	d := CrisisDraft{Fields: []DraftField{}}
	for i := range iv.Notifications {
		if iv.Notifications[i].ID == next.Notification && next.Notification != "" {
			n := iv.Notifications[i]
			d.Notification = &n
		}
	}
	add := func(key, kind, value string, required bool) {
		f := DraftField{Key: key, Kind: kind, Value: value, Missing: strings.TrimSpace(value) == "", Required: required}
		if f.Missing && required {
			d.Missing++
		}
		d.Fields = append(d.Fields, f)
	}
	num := func(n *int) string {
		if n == nil {
			return ""
		}
		return fmt.Sprint(*n)
	}
	add("incident", "text", iv.Key+" · "+iv.Element.Title, true)
	add("detected_at", "date", iv.DetectedAt.UTC().Format(time.RFC3339), true)
	outcomes := []string{}
	refs := []string{}
	for _, c := range iv.Classification {
		if c.Positive {
			outcomes = append(outcomes, c.Name+": "+c.Outcome)
			if c.Reference != "" {
				refs = append(refs, c.Reference)
			}
		}
	}
	add("classification", "list", strings.Join(outcomes, "\n"), true)
	add("legal_reference", "list", strings.Join(refs, "\n"), false)
	add("description", "text", strings.TrimSpace(iv.Element.BodyText), true)
	names := make([]string, 0, len(apps))
	for _, a := range apps {
		names = append(names, a.Ref.Key+" "+a.Ref.Title)
	}
	add("applications", "list", strings.Join(names, "\n"), true)
	add("clients", "number", num(iv.ClientsAffected), true)
	pct := ""
	if iv.ClientsPct != nil {
		pct = fmt.Sprint(*iv.ClientsPct)
	}
	add("clients_pct", "number", pct, false)
	add("downtime", "minutes", num(iv.DowntimeMinutes), true)
	add("data_loss", "list", strings.Join(iv.DataLoss, "\n"), false)
	money := ""
	if iv.EconomicCents != nil {
		money = fmt.Sprint(*iv.EconomicCents)
	}
	add("economic", "money", money, false)
	add("member_states", "number", num(iv.MemberStates), false)
	cause := ""
	if iv.Cause != nil {
		cause = iv.CauseName
		if iv.CauseProvider != nil {
			cause += " · " + iv.CauseProvider.Title
		}
	}
	add("cause", "text", cause, true)
	lead := ""
	if iv.Lead != nil {
		lead = *iv.Lead
	}
	add("lead", "text", lead, true)
	return d
}
