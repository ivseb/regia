package incidents

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/modules/risk/providers"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------------
// Timeline

// Event è una voce della timeline.
type Event struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	Text      string    `json:"text"`
	System    bool      `json:"system"`
	CreatedBy *string   `json:"created_by"`
}

// AddEvent scrive una voce nella timeline dell'incidente, di sistema o di una persona.
func AddEvent(ctx context.Context, tx pgx.Tx, actor engine.Actor, incidentID string, at time.Time, kind, text string, system bool) error {
	return incidentsql.New(tx).InsertEvent(ctx, incidentsql.InsertEventParams{ID: db.NewID(), IncidentID: incidentID, At: at, Kind: kind,
		Text: text, System: system, CreatedBy: OptionalMember(actor.MemberID)})
}

// AddEvent aggiunge una voce alla timeline (incident.manage).
func (s *Service) AddEvent(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, at, kind, text string) (*IncidentView, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.IncidentType)
	if err != nil {
		return nil, err
	}
	if kind == "" {
		kind = "update"
	}
	if !slices.Contains(eventKinds, kind) {
		return nil, engine.InvalidValue("kind", "tipo di evento non ammesso (%s)", strings.Join(eventKinds, ", "))
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 4000 {
		return nil, engine.TooLong("text", 4000, "descrivi l'evento (massimo 4000 caratteri)")
	}
	t, err := ParseTime("at", at)
	if err != nil {
		return nil, err
	}
	if t == nil {
		n := s.NowUTC()
		t = &n
	}
	if t.After(s.NowUTC().Add(5 * time.Minute)) {
		return nil, engine.InvalidCode("validation.risk.timeline_future", "at", "un evento della timeline non può essere nel futuro")
	}
	if err := AddEvent(ctx, tx, actor, el.ID, *t, kind, text, false); err != nil {
		return nil, err
	}
	if kind == "contained" {
		if err := incidentsql.New(tx).MarkContained(ctx, incidentsql.MarkContainedParams{ID: el.ID, At: t}); err != nil {
			return nil, err
		}
	}
	if err := AuditedPayload(ctx, tx, actor, "incident.event", core.IncidentType, el.ID, kindAudit{Kind: kind}); err != nil {
		return nil, err
	}
	return s.IncidentView(ctx, tx, actor, el.ID)
}

func events(ctx context.Context, tx pgx.Tx, incidentID string) ([]Event, error) {
	rows, err := incidentsql.New(tx).IncidentEvents(ctx, incidentID)
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(rows))
	for _, r := range rows {
		out = append(out, Event(r))
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Fatti

func (r *incidentRow) durationHours(now time.Time) float64 {
	end := now
	if r.ResolvedAt != nil {
		end = *r.ResolvedAt
	}
	h := end.Sub(r.DetectedAt).Hours()
	if h < 0 {
		return 0
	}
	return float64(int(h*10)) / 10
}

// setIncidentRowFacts traduce in fatti i criteri d'impatto registrati sull'incidente.
func setIncidentRowFacts(f engine.Facts, r *incidentRow, now time.Time) {
	if r.ClientsAffected != nil {
		f.Set("affected_customers", *r.ClientsAffected)
	}
	f.Set("affected_customers_pct", r.ClientsPct)
	f.Set("duration_hours", r.durationHours(now))
	if r.DowntimeMinutes != nil {
		f.Set("downtime_minutes", *r.DowntimeMinutes)
	}
	var loss []any
	for _, d := range r.DataLoss {
		loss = append(loss, DataLoss[d], d)
	}
	f.Set("data_loss", loss...)
	if r.EconomicCents != nil {
		f.Set("financial_impact", float64(*r.EconomicCents)/100)
	}
	if r.MemberStates != nil {
		f.Set("member_states", *r.MemberStates)
	}
	f.Set("reputational_impact", r.Reputational)
	f.Set("recurring", r.Recurring)
	if r.Cause != nil {
		f.Set("cause", Causes[*r.Cause], *r.Cause)
	}
}

// IncidentFacts calcola i fatti dell'incidente per le regole.
func (s *Service) IncidentFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	r, err := loadIncident(ctx, tx, el.ID, false)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	setIncidentRowFacts(f, r, s.NowUTC())
	impacted, err := core.AllTargetsOf(ctx, tx, core.RelImpacts, el.ID, true)
	if err != nil {
		return err
	}
	critical := false
	var apps []any
	for _, a := range impacted {
		critical = critical || a.Critical
		apps = append(apps, a.Title, a.Key)
	}
	// Anche un asset (servizio) è critico se lo compone un'applicazione con funzione critica.
	q := incidentsql.New(tx)
	assetCritical, err := q.AssetCritical(ctx, incidentsql.AssetCriticalParams{Impacts: core.RelImpacts, IncidentID: el.ID})
	if err != nil {
		return err
	}
	f.Set("critical_function", critical || assetCritical)
	f.Set("applications", apps...)
	maxCrit, err := q.MaxCriticality(ctx, incidentsql.MaxCriticalityParams{Impacts: core.RelImpacts, IncidentID: el.ID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if maxCrit != nil {
		f.Set("max_criticality", providers.CritNames[*maxCrit], *maxCrit)
	}
	var positive []any
	for k, res := range r.Classification {
		if res.Positive {
			positive = append(positive, k, res.Name)
		}
	}
	f.Set("major", r.Major)
	f.Set("classification", positive...)
	counts, err := q.IncidentCounters(ctx, incidentsql.IncidentCountersParams{IncidentID: el.ID, Corrective: core.RelCorrective})
	if err != nil {
		return err
	}
	f.Set("open_notifications", int(counts.OpenNotifications))
	f.Set("corrective_actions", int(counts.Actions))
	f.Set("open_actions", int(counts.OpenActions))
	if r.Postmortem != nil && strings.TrimSpace(r.Postmortem.Summary) != "" {
		f.Set("postmortem", true)
	}
	return nil
}
