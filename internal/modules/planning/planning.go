package planning

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/planning/internal/planboardsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

const (
	requestType = "business_request"
	impactType  = "impact"
	// defaultDurationDays è la durata proposta per un impatto senza stima.
	defaultDurationDays = 5
	// defaultCapacity: giorni/persona a settimana di un team senza capacità indicata.
	defaultCapacity = 5.0
)

var analystRoles = []string{"demand_manager", "pmo", "project_manager", "architect", "technical_analyst"}

// Service è il modulo di pianificazione: legge e scrive le date degli impatti e delle richieste usando il
// motore per permessi, stati e audit.
type Service struct {
	eng *engine.Service
}

// New crea il servizio di pianificazione sopra il motore indicato; non apre connessioni, le transazioni
// arrivano a ogni chiamata.
func New(eng *engine.Service) *Service { return &Service{eng: eng} }

// Task è un impatto nel piano.
type Task struct {
	ID            string   `json:"id"`
	Key           string   `json:"key"`
	Application   string   `json:"application"`
	TeamID        *string  `json:"team_id"`
	Team          *string  `json:"team"`
	State         string   `json:"state"`
	StateCategory string   `json:"state_category"`
	Start         *string  `json:"start"`
	End           *string  `json:"end"`
	EffortDays    *float64 `json:"estimate_effort_days"`
	DependsOn     []string `json:"depends_on"` // id degli impatti da cui dipende
	Capacity      float64  `json:"team_capacity"`
	// Deps: dipendenze tipizzate (fs, ss, ff con ritardo) delle voci di un progetto; se nil
	// valgono DependsOn come fine→inizio. Milestone: voce di durata zero.
	Deps      []Dep `json:"deps,omitempty"`
	Milestone bool  `json:"-"`
}

// RequestWindow è la richiesta con la sua finestra e le scadenze.
type RequestWindow struct {
	ID                 string  `json:"id"`
	Key                string  `json:"key"`
	Title              string  `json:"title"`
	State              string  `json:"state"`
	StateCategory      string  `json:"state_category"`
	Start              *string `json:"start"`
	End                *string `json:"end"`
	DesiredDate        *string `json:"desired_date"`
	RegulatoryDeadline *string `json:"regulatory_deadline"`
	Mandatory          bool    `json:"is_mandatory"`
	Driver             *string `json:"driver"`
	Impacts            int     `json:"impacts"`
	Scheduled          int     `json:"scheduled"`
	PhaseIndex         int     `json:"phase_index"`
	PhaseCount         int     `json:"phase_count"`
	// InProject: la richiesta è confluita in un progetto (progetti): la roadmap di
	// portafoglio la mostra come progetto.
	InProject bool `json:"in_project"`
}

// Plan è il piano di una richiesta.
type Plan struct {
	Request RequestWindow `json:"request"`
	Tasks   []Task        `json:"tasks"`
	CanEdit bool          `json:"can_edit"`
}

func dateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.DateOnly)
	return &s
}

func (s *Service) request(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != requestType {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

func (s *Service) canPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (bool, error) {
	if ok, err := engine.WritesElement(ctx, tx, actor, requestID); err != nil || ok {
		return ok, err
	}
	return engine.HasRole(ctx, tx, requestID, actor.MemberID, analystRoles)
}

// windowOf compone la finestra di una richiesta dalla riga letta; le tre letture hanno la stessa forma.
func windowOf(r planboardsql.RequestWindowRow) RequestWindow {
	return RequestWindow{ID: r.ID, Key: r.Key, Title: r.Title, State: r.State, StateCategory: r.StateCategory,
		Start: dateStr(r.StartAt), End: dateStr(r.DueAt), DesiredDate: dateStr(r.DesiredDate), RegulatoryDeadline: dateStr(r.RegulatoryDeadline),
		Mandatory: r.IsMandatory, Driver: r.Driver, Impacts: int(r.Impacts), Scheduled: int(r.Scheduled), PhaseIndex: int(r.PhaseIndex), InProject: r.InProject}
}

func (s *Service) tasks(ctx context.Context, tx pgx.Tx, requestID string) ([]Task, error) {
	rows, err := planboardsql.New(tx).ImpactTasks(ctx, requestID)
	if err != nil {
		return nil, err
	}
	out := make([]Task, len(rows))
	for i, r := range rows {
		t := Task{ID: r.ID, Key: r.Key, Application: r.Application, TeamID: r.TeamID, Team: r.Team, State: r.State, StateCategory: r.StateCategory,
			Start: dateStr(r.StartAt), End: dateStr(r.DueAt), EffortDays: r.EffortDays, DependsOn: r.DependsOn, Capacity: r.Capacity}
		if t.Capacity <= 0 {
			t.Capacity = defaultCapacity
		}
		out[i] = t
	}
	return out, nil
}

// GetPlan restituisce il piano della richiesta.
func (s *Service) GetPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Plan, error) {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	rows, err := planboardsql.New(tx).RequestWindow(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, engine.ErrNotFound
	}
	p := &Plan{Request: windowOf(rows[0])}
	if p.Tasks, err = s.tasks(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if p.CanEdit, err = s.canPlan(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	return p, nil
}

// Change è uno spostamento applicato (anche a cascata).
type Change struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Start string `json:"start"`
	End   string `json:"end"`
	Cause string `json:"cause"` // moved | cascade | auto
}

// Schedule sposta o ridimensiona un impatto. Con cascade gli impatti che ne dipendono
// (direttamente o no) slittano in avanti quanto serve, mantenendo la loro durata in
// giorni lavorativi. Restituisce tutte le modifiche.
func (s *Service) Schedule(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID, startS, endS string, cascade bool) ([]Change, error) {
	start, err1 := calendar.Parse(startS)
	end, err2 := calendar.Parse(endS)
	if err1 != nil || err2 != nil {
		return nil, engine.DateInvalid("start", "date non valide, formato AAAA-MM-GG")
	}
	if end.Before(start) {
		return nil, engine.InvalidCode("validation.planning.end_before_start", "end", "la fine è prima dell'inizio")
	}
	if end.Sub(start) > 5*365*24*time.Hour {
		return nil, engine.InvalidCode("validation.planning.duration_too_long", "end", "durata eccessiva (massimo 5 anni)")
	}
	requestID, err := planboardsql.New(tx).RequestOfImpact(ctx, impactID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.request(ctx, tx, actor, requestID); err != nil {
		return nil, err
	}
	ok, err := s.canPlan(ctx, tx, actor, requestID)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Il referente del team pianifica il suo perimetro.
		if ok, err = engine.HasRole(ctx, tx, impactID, actor.MemberID, []string{"team_lead", "technical_analyst"}); err != nil || !ok {
			return nil, firstErr(err, engine.ErrForbidden)
		}
	}
	tasks, err := s.tasks(ctx, tx, requestID)
	if err != nil {
		return nil, err
	}
	g := newGraph(tasks)
	changes := []Change{}
	g.set(impactID, calendar.Day(start), calendar.Day(end))
	changes = append(changes, g.change(impactID, "moved"))
	if cascade {
		changes = append(changes, g.cascade(impactID)...)
	}
	if err := s.save(ctx, tx, actor, requestID, g, changes); err != nil {
		return nil, err
	}
	return changes, nil
}

// autoPlanBase è il primo giorno in cui l'autopianificazione può far cominciare un lavoro: quello indicato, altrimenti l'inizio della richiesta se è nel futuro, altrimenti domani.
func autoPlanBase(el *engine.Element, from string) (time.Time, error) {
	base := calendar.NextWorkday(time.Now())
	if el.StartAt != nil && el.StartAt.After(base) {
		base = calendar.NextWorkday(*el.StartAt)
	}
	if from != "" {
		t, err := calendar.Parse(from)
		if err != nil {
			return base, engine.DateInvalid("from", "data non valida, formato AAAA-MM-GG")
		}
		base = calendar.NextWorkday(t)
	}
	return base, nil
}

// taskStart è il giorno di inizio di un impatto: dopo la fine di tutte le sue dipendenze non annullate, mai prima di base.
func taskStart(g *graph, n *node, base time.Time) time.Time {
	start := base
	for _, p := range n.t.DependsOn {
		if pn, ok := g.nodes[p]; ok && pn.end != nil && pn.t.StateCategory != "cancelled" {
			if a := calendar.AfterEnd(*pn.end); a.After(start) {
				start = a
			}
		}
	}
	return start
}

// taskDays è la durata in giorni lavorativi: la stima divisa per la capacità giornaliera del team.
func taskDays(n *node) int {
	days := defaultDurationDays
	if n.t.EffortDays != nil && *n.t.EffortDays == 0 {
		// Una stima esplicita di zero non è una stima mancante.
		days = 1
	} else if n.t.EffortDays != nil {
		days = int(math.Ceil(*n.t.EffortDays / (n.t.Capacity / 5)))
	}
	return days
}

// AutoPlan dà le date agli impatti senza date (o a tutti con replan) rispettando le
// dipendenze. La durata è la stima divisa per la capacità giornaliera del team.
func (s *Service) AutoPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, replan bool, from string) ([]Change, error) {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canPlan(ctx, tx, actor, el.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	base, err := autoPlanBase(el, from)
	if err != nil {
		return nil, err
	}
	tasks, err := s.tasks(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	g := newGraph(tasks)
	order, err := g.topo()
	if err != nil {
		return nil, err
	}
	changes := []Change{}
	for _, id := range order {
		n := g.nodes[id]
		if n.t.StateCategory == "cancelled" || (n.start != nil && !replan) {
			continue
		}
		start := taskStart(g, n, base)
		days := taskDays(n)
		g.set(id, start, calendar.EndAfter(start, days))
		changes = append(changes, g.change(id, "auto"))
	}
	if err := s.save(ctx, tx, actor, el.ID, g, changes); err != nil {
		return nil, err
	}
	return changes, nil
}

// ShiftRequest sposta l'intera richiesta (finestra e impatti) di delta giorni di calendario;
// senza impatti pianificati imposta la finestra indicata.
func (s *Service) ShiftRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, startS, endS string) ([]Change, error) {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canPlan(ctx, tx, actor, el.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	start, err1 := calendar.Parse(startS)
	end, err2 := calendar.Parse(endS)
	if err1 != nil || err2 != nil || end.Before(start) {
		return nil, engine.DateInvalid("start", "finestra non valida (AAAA-MM-GG, fine dopo l'inizio)")
	}
	tasks, err := s.tasks(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	g := newGraph(tasks)
	changes := []Change{}
	if el.StartAt != nil && g.scheduled() > 0 {
		delta := calendar.Day(start).Sub(calendar.Day(*el.StartAt))
		for _, id := range g.ids {
			n := g.nodes[id]
			if n.start == nil {
				continue
			}
			dur := calendar.Workdays(*n.start, *n.end)
			ns := calendar.NextWorkday(n.start.Add(delta))
			g.set(id, ns, calendar.EndAfter(ns, dur))
			changes = append(changes, g.change(id, "moved"))
		}
		if err := s.save(ctx, tx, actor, el.ID, g, changes); err != nil {
			return nil, err
		}
		return changes, nil
	}
	if err := planboardsql.New(tx).SetRequestWindow(ctx, planboardsql.SetRequestWindowParams{ID: el.ID, StartAt: calendar.Day(start), DueAt: calendar.Day(end),
		UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "schedule", "window", windowPayload{Start: startS, End: endS}, nil); err != nil {
		return nil, err
	}
	return changes, audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.window", EntityType: requestType, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, windowPayload{Start: startS, End: endS})
}

// save scrive le date cambiate, aggiorna la finestra della richiesta (inviluppo degli
// impatti pianificati) e registra storia e audit.
func (s *Service) save(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string, g *graph, changes []Change) error {
	q := planboardsql.New(tx)
	for _, c := range changes {
		n := g.nodes[c.ID]
		if err := q.SetImpactDates(ctx, planboardsql.SetImpactDatesParams{ID: c.ID, StartAt: *n.start, DueAt: *n.end, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, c.ID, actor.MemberID, "schedule", c.Cause, windowPayload{Start: c.Start, End: c.End}, nil); err != nil {
			return err
		}
	}
	if err := q.FitRequestWindow(ctx, requestID); err != nil {
		return err
	}
	if len(changes) == 0 {
		return nil
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.update", EntityType: requestType, EntityID: requestID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, changesAudit{Changes: changes})
}

// Roadmap elenca le richieste aperte (o tutte) con finestra, fasi e scadenze.
// Chi legge solo alcune unità vede le richieste del suo perimetro: le filtra la RLS sugli elementi.
func (s *Service) Roadmap(ctx context.Context, tx pgx.Tx, actor engine.Actor, includeClosed bool) ([]RequestWindow, error) {
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	pq := planboardsql.New(tx)
	list := []RequestWindow{}
	if includeClosed {
		rows, err := pq.FullRoadmap(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			list = append(list, windowOf(planboardsql.RequestWindowRow(r)))
		}
	} else {
		rows, err := pq.OpenRoadmap(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			list = append(list, windowOf(planboardsql.RequestWindowRow(r)))
		}
	}
	t, err := engine.LoadType(ctx, tx, requestType)
	if err != nil {
		return list, nil
	}
	main := []string{}
	for _, st := range t.States {
		if !st.OffPath {
			main = append(main, st.Name)
		}
	}
	for i := range list {
		list[i].PhaseCount = len(main)
		list[i].PhaseIndex = slices.Index(main, list[i].State)
	}
	return list, nil
}

// TeamLoad è il carico settimanale di un team.
type TeamLoad struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Capacity float64    `json:"capacity_days_week"`
	Weeks    []WeekLoad `json:"weeks"`
	// cal: il calendario del team (sua sede o predefinito): giorni lavorativi, chiusure, patrono.
	cal *calendar.Calendar
}

// WeekLoad è il carico di una settimana di un team: giorni di lavoro assegnati dagli impatti pianificati e
// capacità disponibile (festività e assenze escluse), in giorni. Week è il lunedì.
type WeekLoad struct {
	Week     string  `json:"week"` // lunedì AAAA-MM-GG
	Load     float64 `json:"load_days"`
	Capacity float64 `json:"capacity_days"`
}

func monday(t time.Time) time.Time {
	t = calendar.Day(t)
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
}

// Load distribuisce la stima di ogni impatto pianificato sui suoi giorni lavorativi e
// la somma per team e settimana, accanto alla capacità della settimana (festività escluse).
func (s *Service) Load(ctx context.Context, tx pgx.Tx, actor engine.Actor, fromS, toS string) ([]TeamLoad, error) {
	if !actor.Has("element.read") {
		return nil, engine.ErrForbidden
	}
	from, err1 := calendar.Parse(fromS)
	to, err2 := calendar.Parse(toS)
	if err1 != nil || err2 != nil || to.Before(from) || to.Sub(from) > 3*366*24*time.Hour {
		return nil, engine.DateInvalid("from", "intervallo non valido (AAAA-MM-GG, al massimo 3 anni)")
	}
	from, to = monday(from), monday(to).AddDate(0, 0, 6)
	teamRows, err := planboardsql.New(tx).TeamsForLoad(ctx)
	if err != nil {
		return nil, err
	}
	teams, idx, err := s.teamWeeks(ctx, tx, teamRows, from, to)
	if err != nil {
		return nil, err
	}
	if err := applyAbsences(ctx, tx, teams, idx, from, to); err != nil {
		return nil, err
	}
	efforts, err := planboardsql.New(tx).TeamEfforts(ctx, planboardsql.TeamEffortsParams{FromAt: from, ToAt: to})
	if err != nil {
		return nil, err
	}
	addEfforts(teams, idx, efforts, from, to)
	for i := range teams {
		for j := range teams[i].Weeks {
			teams[i].Weeks[j].Load = math.Round(teams[i].Weeks[j].Load*10) / 10
		}
	}
	return teams, nil
}

// teamWeeks prepara i team con il loro calendario e, per ogni settimana tra from e to, la capacità (festività escluse).
func (s *Service) teamWeeks(ctx context.Context, tx pgx.Tx, teamRows []planboardsql.TeamsForLoadRow, from, to time.Time) ([]TeamLoad, map[string]int, error) {
	teams := make([]TeamLoad, len(teamRows))
	for i, r := range teamRows {
		teams[i] = TeamLoad{ID: r.ID, Name: r.Name, Capacity: r.Capacity}
		if teams[i].Capacity <= 0 {
			teams[i].Capacity = defaultCapacity
		}
	}
	// I calendari si leggono una volta sola: ogni team ha il suo (team, sede o predefinito).
	cals, err := calendar.Load(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	idx := map[string]int{}
	weeks := []time.Time{}
	for w := from; !w.After(to); w = w.AddDate(0, 0, 7) {
		weeks = append(weeks, w)
	}
	for i := range teams {
		idx[teams[i].ID] = i
		teams[i].cal = cals.ForTeam(teams[i].ID)
		nominal := float64(teams[i].cal.Nominal())
		teams[i].Weeks = make([]WeekLoad, len(weeks))
		for j, w := range weeks {
			// Capacità della settimana: la capacità piena per i giorni lavorativi che ha,
			// sul numero di giorni lavorativi di una settimana normale del calendario.
			teams[i].Weeks[j] = WeekLoad{Week: w.Format(time.DateOnly),
				Capacity: math.Round(teams[i].Capacity*float64(teams[i].cal.Workdays(w, w.AddDate(0, 0, 6)))/nominal*10) / 10}
		}
	}
	return teams, idx, nil
}

// addEfforts distribuisce lo sforzo di ogni impatto sui giorni lavorativi del team, sommandolo al carico della settimana.
func addEfforts(teams []TeamLoad, idx map[string]int, efforts []planboardsql.TeamEffortsRow, from, to time.Time) {
	for _, e := range efforts {
		i, ok := idx[e.TeamID]
		if !ok {
			continue
		}
		cal := teams[i].cal
		st, en := e.StartAt, e.DueAt
		n := cal.Workdays(st, en)
		if n == 0 {
			continue
		}
		per := e.EffortDays / float64(n)
		for d := calendar.Day(st); !d.After(calendar.Day(en)); d = d.AddDate(0, 0, 1) {
			if d.Before(from) || d.After(to) || !cal.Workday(d) {
				continue
			}
			j := int(monday(d).Sub(from).Hours() / 24 / 7)
			teams[i].Weeks[j].Load += per
		}
	}
}

func firstErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}
