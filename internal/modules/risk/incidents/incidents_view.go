package incidents

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/privacy"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/incidentsql"
)

// ---------------------------------------------------------------------------
// Vista e registro

// IncidentView è la pagina dell'incidente.
type IncidentView struct {
	Element         *engine.Element `json:"element"`
	Key             string          `json:"key"`
	DetectedAt      time.Time       `json:"detected_at"`
	ClassifiedAt    *time.Time      `json:"classified_at"`
	ContainedAt     *time.Time      `json:"contained_at"`
	ResolvedAt      *time.Time      `json:"resolved_at"`
	DurationHours   float64         `json:"duration_hours"`
	Major           bool            `json:"major"`
	Classification  []SchemeResult  `json:"classification"`
	ClientsAffected *int            `json:"clients_affected"`
	ClientsPct      *float64        `json:"clients_affected_pct"`
	DowntimeMinutes *int            `json:"downtime_minutes"`
	DataLoss        []string        `json:"data_loss"`
	EconomicCents   *int64          `json:"economic_impact_cents"`
	MemberStates    *int            `json:"member_states"`
	Reputational    bool            `json:"reputational"`
	Recurring       bool            `json:"recurring"`
	Cause           *string         `json:"cause"`
	CauseName       string          `json:"cause_name"`
	CauseProvider   *core.Ref       `json:"cause_provider"`
	// PhaseMove: cosa è successo alla fase quando si è registrata la risoluzione (solo nella risposta di UpdateIncident).
	PhaseMove     *PhaseMove      `json:"phase_move,omitempty"`
	LeadID        *string         `json:"lead_id"`
	Lead          *string         `json:"lead"`
	Impacted      []core.Ref      `json:"impacted"`
	Risks         []core.Ref      `json:"risks"`
	Events        []Event         `json:"events"`
	Notifications []Notification  `json:"notifications"`
	Postmortem    *Postmortem     `json:"postmortem"`
	PostmortemAt  *time.Time      `json:"postmortem_at"`
	PostmortemBy  *string         `json:"postmortem_by"`
	Actions       []ActionRef     `json:"actions"`
	Options       IncidentOptions `json:"options"`
	// Voluntary: le notifiche volontarie che si possono preparare (notice_templates.go).
	Voluntary []VoluntaryOption `json:"voluntary"`
	Can       IncidentCan       `json:"can"`
	// Privacy: possibile violazione di dati personali, con la scadenza del Garante; nil se l'incidente non tocca dati personali.
	Privacy *privacy.IncidentNotice `json:"privacy"`
}

// IncidentView restituisce l'incidente con timeline, notifiche, postmortem e azioni.
func (s *Service) IncidentView(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*IncidentView, error) {
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.IncidentType)
	if err != nil {
		return nil, err
	}
	r, err := loadIncident(ctx, tx, el.ID, false)
	if err != nil {
		return nil, err
	}
	v := &IncidentView{Element: el, Key: r.Key, DetectedAt: r.DetectedAt, ClassifiedAt: r.ClassifiedAt, ContainedAt: r.ContainedAt,
		ResolvedAt: r.ResolvedAt, DurationHours: r.durationHours(s.NowUTC()), Major: r.Major, Classification: []SchemeResult{},
		ClientsAffected: r.ClientsAffected, ClientsPct: r.ClientsPct, DowntimeMinutes: r.DowntimeMinutes, DataLoss: r.DataLoss,
		EconomicCents: r.EconomicCents, MemberStates: r.MemberStates, Reputational: r.Reputational, Recurring: r.Recurring, Cause: r.Cause,
		Postmortem: r.Postmortem, PostmortemAt: r.PostmortemAt, PostmortemBy: r.PostmortemBy,
		Options: IncidentOptions{DataLoss: DataLoss, Cause: Causes}}
	if r.Cause != nil {
		v.CauseName = Causes[*r.Cause]
	}
	if v.CauseProvider, err = causeProviderRef(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	schemes, err := s.Schemes(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	for _, sc := range schemes {
		if res, ok := r.Classification[sc.Key]; ok {
			v.Classification = append(v.Classification, res)
		}
	}
	if v.LeadID, v.Lead, err = core.HolderName(ctx, tx, el.ID, core.RoleIncidentLead); err != nil {
		return nil, err
	}
	if v.Impacted, err = core.TargetsOf(ctx, tx, core.RelImpacts, el.ID, true); err != nil {
		return nil, err
	}
	if v.Risks, err = core.TargetsOf(ctx, tx, core.RelMaterializes, el.ID, true); err != nil {
		return nil, err
	}
	if v.Events, err = events(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if v.Notifications, err = notificationsAt(ctx, tx, el.ID, s.NowUTC()); err != nil {
		return nil, err
	}
	if v.Actions, err = correctiveActions(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if v.Voluntary, err = s.VoluntaryOptions(ctx, tx, v); err != nil {
		return nil, err
	}
	if v.Privacy, err = privacy.IncidentPrivacy(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	manage := actor.Has(core.PermIncident)
	v.Can = IncidentCan{Manage: manage}
	return v, nil
}

func causeProviderRef(ctx context.Context, tx pgx.Tx, incidentID string) (*core.Ref, error) {
	rows, err := incidentsql.New(tx).CauseProvider(ctx, incidentID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	r := core.Ref(rows[0])
	return &r, nil
}

// IncidentItem è una riga dell'elenco degli incidenti.
type IncidentItem struct {
	ID            string     `json:"id"`
	Key           string     `json:"key"`
	Title         string     `json:"title"`
	Phase         string     `json:"phase"`
	PhaseCategory string     `json:"phase_category"`
	DetectedAt    time.Time  `json:"detected_at"`
	ResolvedAt    *time.Time `json:"resolved_at"`
	Major         bool       `json:"major"`
	Outcomes      []string   `json:"outcomes"`
	OpenNotices   int        `json:"open_notifications"`
	NextDue       *time.Time `json:"next_due"`
	NextStage     string     `json:"next_stage"`
	Impacted      []string   `json:"impacted"`
}

// incidentsShown è quanti incidenti dà al massimo l'elenco, dai più recenti.
const incidentsShown = 500

// Incidents elenca gli incidenti (element.read); open = solo quelli non chiusi. more dice che ce ne sono altri, più vecchi.
func (s *Service) Incidents(ctx context.Context, tx pgx.Tx, actor engine.Actor, q string, open, major bool) (out []IncidentItem, more bool, err error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, false, err
	}
	rows, err := incidentsql.New(tx).ListIncidents(ctx, incidentsql.ListIncidentsParams{Q: strings.TrimSpace(q), OpenOnly: open, MajorOnly: major,
		SeesAll: core.SeesAll(actor, core.IncidentType), Member: OptionalMember(actor.MemberID), MaxRows: incidentsShown + 1})
	if err != nil {
		return nil, false, err
	}
	if more = len(rows) > incidentsShown; more {
		rows = rows[:incidentsShown]
	}
	list := make([]*incidentRow, 0, len(rows))
	for _, rec := range rows {
		r, err := incidentRecord(rec).row()
		if err != nil {
			return nil, false, err
		}
		list = append(list, r)
	}
	notices, err := s.OpenNotifications(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	out = []IncidentItem{}
	for _, r := range list {
		it := IncidentItem{ID: r.ID, Key: r.Key, Title: r.Title, Phase: r.Phase, PhaseCategory: r.PhaseCat, DetectedAt: r.DetectedAt, ResolvedAt: r.ResolvedAt, Major: r.Major,
			Outcomes: []string{}, Impacted: []string{}}
		for _, res := range r.Classification {
			if res.Positive {
				it.Outcomes = append(it.Outcomes, res.Name)
			}
		}
		slices.Sort(it.Outcomes)
		for _, n := range notices {
			if n.IncidentID != r.ID {
				continue
			}
			it.OpenNotices++
			if n.DueAt != nil && (it.NextDue == nil || n.DueAt.Before(*it.NextDue)) {
				it.NextDue, it.NextStage = n.DueAt, n.SchemeName+" · "+n.StageName
			}
		}
		imp, err := core.TargetsOf(ctx, tx, core.RelImpacts, r.ID, true)
		if err != nil {
			return nil, false, err
		}
		for _, x := range imp {
			it.Impacted = append(it.Impacted, x.Title)
		}
		out = append(out, it)
	}
	return out, more, nil
}

// PreviewScheme valida uno schema (anche non salvato) e, se c'è un incidente, ne mostra
// l'esito sui suoi fatti: serve all'anteprima nella configurazione.
func (s *Service) PreviewScheme(ctx context.Context, tx pgx.Tx, actor engine.Actor, sc config.Scheme, incidentRef string) (*SchemeResult, error) {
	if !config.CanConfigureSchemes(actor) {
		return nil, engine.ErrForbidden
	}
	if err := sc.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(incidentRef) == "" {
		return nil, nil
	}
	el, err := s.ResolveTyped(ctx, tx, actor, incidentRef, core.IncidentType)
	if err != nil {
		return nil, err
	}
	facts, err := s.Eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	res := evalScheme(sc, facts)
	res.At = s.NowUTC()
	return &res, nil
}
