package risk

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/privacy"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

import (
	"encoding/json"
	"regia/internal/engine/notify"
	"regia/internal/platform/db"
)

// Incidenti: criteri di impatto, timeline, applicazioni impattate, classificazione con gli
// schemi del tenant, notifiche normative con scadenze, postmortem e azioni correttive.

var dataLoss = map[string]string{"availability": "disponibilità", "integrity": "integrità", "confidentiality": "riservatezza", "authenticity": "autenticità"}

var causes = map[string]string{"cyber": "attacco informatico", "process": "errore di processo", "system": "guasto di sistema", "external": "evento esterno", "human": "errore umano", "provider": "fornitore terzo"}

var eventKinds = []string{"detected", "classified", "contained", "resolved", "update", "communication", "decision", "notification", "action", "closed"}

// causeCodes sono i valori proposti per il fatto «cause»; il fatto porta anche il nome italiano,
// così le condizioni già scritte con il nome continuano a valere.
func causeCodes() []string {
	out := make([]string, 0, len(causes))
	for k := range causes {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func normFrom(m map[string]string, s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", true
	}
	for en, it := range m {
		if s == en || s == it {
			return en, true
		}
	}
	return "", false
}

// incidentRow è la riga di ext_incident con i dati dell'elemento.
type incidentRow struct {
	ID, Key, Title, Body      string
	Phase, PhaseCat           string
	DetectedAt                time.Time
	ClassifiedAt, ContainedAt *time.Time
	ResolvedAt                *time.Time
	Major                     bool
	Classification            map[string]SchemeResult
	ClientsAffected           *int
	ClientsPct                *float64
	DowntimeMinutes           *int
	DataLoss                  []string
	EconomicCents             *int64
	MemberStates              *int
	Reputational, Recurring   bool
	Cause                     *string
	Postmortem                *Postmortem
	PostmortemAt              *time.Time
	PostmortemBy              *string
}

// Postmortem è l'analisi dopo la risoluzione.
type Postmortem struct {
	Summary   string `json:"summary"`
	RootCause string `json:"root_cause"`
	Lessons   string `json:"lessons"`
}

// IncidentInput crea o modifica un incidente. Nella modifica solo i campi valorizzati cambiano.
type IncidentInput struct {
	Title           *string  `json:"title"`
	Description     *string  `json:"description"`
	DetectedAt      *string  `json:"detected_at"`
	ContainedAt     *string  `json:"contained_at"`
	ResolvedAt      *string  `json:"resolved_at"`
	ClientsAffected *int     `json:"clients_affected"`
	ClientsPct      *float64 `json:"clients_affected_pct"`
	DowntimeMinutes *int     `json:"downtime_minutes"`
	DataLoss        []string `json:"data_loss"`
	EconomicCents   *int64   `json:"economic_impact_cents"`
	MemberStates    *int     `json:"member_states"`
	Reputational    *bool    `json:"reputational"`
	Recurring       *bool    `json:"recurring"`
	Cause           *string  `json:"cause"`
	// CauseProvider: il fornitore ICT (chiave o id) quando la causa è «fornitore terzo»; vuoto lo toglie.
	CauseProvider *string  `json:"cause_provider"`
	LeadID        *string  `json:"lead_id"`
	Impacted      []string `json:"impacted"` // solo alla creazione: applicazioni o asset (chiavi o id)
	// Clear: i numeri da svuotare, per nome (clients_affected, economic_impact_cents…). Un numero che manca resta com'è:
	// per dire «non lo so più» va detto qui.
	Clear []string `json:"clear"`
}

func parseTime(field, v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.Parse(layout, v); err == nil {
			t = t.UTC()
			return &t, nil
		}
	}
	return nil, engine.InvalidCode("validation.risk.datetime_invalid", field, "data e ora non valide (ISO 8601, es. 2026-11-24T09:30:00Z)")
}

func (in *IncidentInput) validate() error {
	for f, v := range map[string]*int{"clients_affected": in.ClientsAffected, "downtime_minutes": in.DowntimeMinutes, "member_states": in.MemberStates} {
		if v != nil && *v < 0 {
			return engine.InvalidCode("validation.not_negative", f, "non può essere negativo")
		}
	}
	if in.ClientsPct != nil && (*in.ClientsPct < 0 || *in.ClientsPct > 100) {
		return engine.InvalidCode("validation.percent_range", "clients_affected_pct", "percentuale tra 0 e 100")
	}
	if in.EconomicCents != nil && *in.EconomicCents < 0 {
		return engine.InvalidCode("validation.not_negative", "economic_impact_cents", "non può essere negativo")
	}
	if in.DataLoss != nil {
		out := []string{}
		for _, d := range in.DataLoss {
			k, ok := normFrom(dataLoss, d)
			if !ok {
				return engine.InvalidValue("data_loss", "perdita di dati %q non ammessa (disponibilità, integrità, riservatezza, autenticità)", d)
			}
			if k != "" && !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
		in.DataLoss = out
	}
	if in.Cause != nil {
		k, ok := normFrom(causes, *in.Cause)
		if !ok {
			return engine.InvalidValue("cause", "causa non ammessa")
		}
		in.Cause = &k
	}
	return nil
}

// canReport: chi crea elementi può segnalare un incidente; chi gestisce gli incidenti anche, e chi
// ha «Segnalare rischi e incidenti» (risk.report, il ruolo «Sicurezza operativa»).
func canReport(actor engine.Actor) bool {
	return actor.Has(rbac.ElementWrite) || actor.Has(PermIncident) || actor.Has(rbac.RiskReport)
}

// canReportRisk: chi può segnalare un rischio (titolo, valutazione inerente, cosa è esposto).
func canReportRisk(actor engine.Actor) bool {
	return actor.Has(PermAdmin) || actor.Has(rbac.ElementWrite) || actor.Has(rbac.RiskReport)
}

// CreateIncident registra un incidente (element.write o incident.manage).
func (s *Service) CreateIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, in IncidentInput) (*IncidentView, error) {
	if !canReport(actor) {
		return nil, engine.ErrForbidden
	}
	if ok, err := typeExists(ctx, tx, IncidentType); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidCode("validation.risk.incidents_not_configured", "type", "gli incidenti non sono configurati in questo tenant")
	}
	if in.Title == nil {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	detected, err := s.detectionTime(in)
	if err != nil {
		return nil, err
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: IncidentSpace, TypeKey: IncidentType, Title: *in.Title,
		BodyText: sqlval.Deref(in.Description), DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := incidentsql.New(tx).InsertIncident(ctx, incidentsql.InsertIncidentParams{ID: el.ID, DetectedAt: *detected}); err != nil {
		return nil, err
	}
	in.DetectedAt = nil
	if err := s.writeIncident(ctx, tx, el.ID, in); err != nil {
		return nil, err
	}
	if err := s.writeCauseProvider(ctx, tx, actor, el.ID, in); err != nil {
		return nil, err
	}
	lead := sqlval.Deref(in.LeadID)
	if lead == "" && actor.Has(PermIncident) {
		lead = actor.MemberID
	}
	if err := setOwner(ctx, tx, actor, el.ID, RoleIncidentLead, lead); err != nil {
		return nil, err
	}
	for _, t := range in.Impacted {
		if err := s.linkImpacted(ctx, tx, actor, el.ID, t); err != nil {
			return nil, err
		}
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := auditedPayload(ctx, tx, actor, "incident.create", IncidentType, el.ID, incidentCreatedAudit{DetectedAt: detected.Format(time.RFC3339)}); err != nil {
		return nil, err
	}
	// Dati personali colpiti: il DPO lo sa subito, con la scadenza del Garante.
	if err := privacy.AlertDPO(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	return s.IncidentView(ctx, tx, actor, el.ID)
}

func (s *Service) writeIncident(ctx context.Context, tx pgx.Tx, id string, in IncidentInput) error {
	detected, err := parseTime("detected_at", sqlval.Deref(in.DetectedAt))
	if err != nil {
		return err
	}
	contained, err := parseTime("contained_at", sqlval.Deref(in.ContainedAt))
	if err != nil {
		return err
	}
	resolved, err := parseTime("resolved_at", sqlval.Deref(in.ResolvedAt))
	if err != nil {
		return err
	}
	clear := in.Clear
	if clear == nil {
		clear = []string{}
	}
	return incidentsql.New(tx).UpdateIncidentFields(ctx, incidentsql.UpdateIncidentFieldsParams{ID: id, DetectedAt: detected,
		SetContained: in.ContainedAt != nil, ContainedAt: contained, SetResolved: in.ResolvedAt != nil, ResolvedAt: resolved, Clear: clear,
		ClientsAffected: in.ClientsAffected, ClientsPct: in.ClientsPct, DowntimeMinutes: in.DowntimeMinutes, DataLoss: in.DataLoss,
		EconomicCents: in.EconomicCents, MemberStates: in.MemberStates, Reputational: in.Reputational, Recurring: in.Recurring,
		SetCause: in.Cause != nil, Cause: sqlval.Deref(in.Cause)})
}

// writeCauseProvider registra il fornitore ICT che ha causato l'incidente. Se la causa non è
// «fornitore terzo» il fornitore si toglie; se si indica un fornitore senza causa, la causa
// diventa «fornitore terzo».
func (s *Service) writeCauseProvider(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in IncidentInput) error {
	q := incidentsql.New(tx)
	if in.Cause != nil && *in.Cause != "provider" {
		return q.ClearCauseProvider(ctx, id)
	}
	if in.CauseProvider == nil {
		return nil
	}
	ref := strings.TrimSpace(*in.CauseProvider)
	if ref == "" {
		return q.ClearCauseProvider(ctx, id)
	}
	p, err := s.resolveTyped(ctx, tx, actor, ref, ProviderType)
	if errors.Is(err, engine.ErrNotFound) {
		return engine.NotFound("cause_provider", "provider", "fornitore %q inesistente", ref)
	}
	if err != nil {
		return err
	}
	return q.SetCauseProvider(ctx, incidentsql.SetCauseProviderParams{ID: id, ProviderID: &p.ID})
}

// UpdateIncident modifica criteri e momenti dell'incidente (incident.manage). Se è già
// classificato, la classificazione si ripete: un incidente può diventare grave dopo.
func (s *Service) UpdateIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in IncidentInput) (*IncidentView, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.resolveTyped(ctx, tx, actor, ref, IncidentType)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	cur, err := loadIncident(ctx, tx, el.ID, true)
	if err != nil {
		return nil, err
	}
	if in.Title != nil || in.Description != nil {
		if _, err := s.eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Title: in.Title, BodyText: in.Description}); err != nil {
			return nil, err
		}
	}
	if err := s.writeIncident(ctx, tx, el.ID, in); err != nil {
		return nil, err
	}
	if err := s.writeCauseProvider(ctx, tx, actor, el.ID, in); err != nil {
		return nil, err
	}
	if in.LeadID != nil {
		if err := changeOwner(ctx, tx, actor, el.ID, RoleIncidentLead, *in.LeadID); err != nil {
			return nil, err
		}
	}
	if err := recordMilestoneEvents(ctx, tx, actor, el.ID, in, cur); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "incident.update", IncidentType, el.ID, nil); err != nil {
		return nil, err
	}
	if cur.ClassifiedAt != nil {
		if _, err := s.classify(ctx, tx, actor, el.ID, true); err != nil {
			return nil, err
		}
	}
	var move *PhaseMove
	if at, _ := parseTime("", sqlval.Deref(in.ResolvedAt)); at != nil && cur.ResolvedAt == nil {
		if move, err = s.advanceOnResolution(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
	}
	v, err := s.IncidentView(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	v.PhaseMove = move
	return v, nil
}

// PhaseMove dice che cosa è successo alla fase dell'incidente quando si è registrata la
// risoluzione: «moved» se è passato alla fase di risoluzione, «choose» se il processo non lo
// consente da lì e deve scegliere la persona tra i passaggi disponibili.
type PhaseMove struct {
	Status  string            `json:"status"` // moved | choose
	Phase   string            `json:"phase,omitempty"`
	Target  string            `json:"target,omitempty"` // la fase di risoluzione del processo, se c'è
	Message string            `json:"message"`
	Options []PhaseMoveOption `json:"options"`
}

// PhaseMoveOption è un passaggio avanti disponibile all'attore.
type PhaseMoveOption struct {
	To    string `json:"to"`
	Label string `json:"label"`
}

// advanceOnResolution porta l'incidente alla fase di risoluzione del suo processo (quella la
// cui regola d'ingresso registra la risoluzione) se c'è un passaggio diretto e libero da lì;
// altrimenti elenca i passaggi avanti possibili perché la persona scelga. Nessun effetto se
// l'incidente è già in quella fase o oltre.
func (s *Service) advanceOnResolution(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*PhaseMove, error) {
	el, err := s.eng.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	target, err := s.eng.EntryPhaseWithAction(ctx, tx, el, ActionIncident, "resolved")
	if err != nil {
		return nil, err
	}
	if target != "" {
		beyond, err := s.eng.AtOrBeyondPhase(ctx, tx, el, target)
		if err != nil || beyond {
			return nil, err
		}
	} else if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return nil, nil
	}
	avail, err := s.eng.Available(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if target != "" {
		for _, t := range avail {
			if strings.EqualFold(t.To, target) && len(t.Blocked) == 0 && (!t.CommentRequired) {
				if _, err := s.eng.Transition(ctx, tx, actor, el.ID, t.To, "", engine.TransitionOpts{}); err != nil {
					return nil, err
				}
				return &PhaseMove{Status: "moved", Phase: t.To, Target: target, Options: []PhaseMoveOption{},
					Message: fmt.Sprintf("Risoluzione registrata: l'incidente è passato alla fase «%s».", t.To)}, nil
			}
		}
	}
	mv := &PhaseMove{Status: "choose", Target: target, Options: []PhaseMoveOption{}}
	for _, t := range avail {
		if t.Forward && len(t.Blocked) == 0 {
			mv.Options = append(mv.Options, PhaseMoveOption{To: t.To, Label: t.Label})
		}
	}
	switch {
	case len(mv.Options) == 0:
		mv.Message = fmt.Sprintf("Risoluzione registrata, ma l'incidente resta in fase «%s» e non hai un passaggio avanti disponibile: chiedi a chi gestisce l'incidente di portarlo avanti.", el.State)
	case target != "":
		mv.Message = fmt.Sprintf("Risoluzione registrata. Dalla fase «%s» il processo non porta direttamente a «%s»: scegli la fase.", el.State, target)
	default:
		mv.Message = "Risoluzione registrata. Il processo non ha una fase di risoluzione: scegli in quale fase portare l'incidente."
	}
	return mv, nil
}

func (s *Service) linkImpacted(ctx context.Context, tx pgx.Tx, actor engine.Actor, incidentID, target string) error {
	t, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(target))
	if errors.Is(err, engine.ErrNotFound) {
		return engine.NotFound("target", "element", "elemento %q inesistente", target)
	}
	if err != nil {
		return err
	}
	switch t.TypeKey {
	case AppType, AssetType:
		_, err = relate(ctx, tx, actor, RelImpacts, incidentID, t.ID)
	case RiskType:
		_, err = relate(ctx, tx, actor, RelMaterializes, incidentID, t.ID)
	case changemodel.ChangeType:
		// L'incidente è stato causato da un change: se era standard, il suo modello riceve la proposta di revoca.
		if err = changemodel.EnsureRelation(ctx, tx); err != nil {
			return err
		}
		var added bool
		if added, err = relate(ctx, tx, actor, changemodel.RelCausedByChange, incidentID, t.ID); err == nil && added && s.models != nil {
			err = s.models.OnIncidentLinked(ctx, tx, actor, incidentID, t.ID)
		}
	default:
		return engine.InvalidParams("validation.risk.incident_link_kind", "target", map[string]any{"kind": t.TypeName}, "un incidente si collega ad applicazioni, asset (servizi) o rischi (non a %s)", t.TypeName)
	}
	return err
}

// LinkIncident collega un'applicazione o un asset impattato, oppure un rischio che si è
// concretizzato (incident.manage). Se l'incidente è classificato si riclassifica.
func (s *Service) LinkIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string, remove bool) (*IncidentView, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.resolveTyped(ctx, tx, actor, ref, IncidentType)
	if err != nil {
		return nil, err
	}
	if remove {
		t, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(target))
		if err != nil {
			return nil, err
		}
		rel := RelImpacts
		switch t.TypeKey {
		case RiskType:
			rel = RelMaterializes
		case changemodel.ChangeType:
			rel = changemodel.RelCausedByChange
		}
		if err := unrelate(ctx, tx, actor, rel, el.ID, t.ID); err != nil {
			return nil, err
		}
	} else if err := s.linkImpacted(ctx, tx, actor, el.ID, target); err != nil {
		return nil, err
	} else if err := privacy.AlertDPO(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	cur, err := loadIncident(ctx, tx, el.ID, false)
	if err != nil {
		return nil, err
	}
	if cur.ClassifiedAt != nil {
		if _, err := s.classify(ctx, tx, actor, el.ID, true); err != nil {
			return nil, err
		}
	}
	return s.IncidentView(ctx, tx, actor, el.ID)
}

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

func addEvent(ctx context.Context, tx pgx.Tx, actor engine.Actor, incidentID string, at time.Time, kind, text string, system bool) error {
	return incidentsql.New(tx).InsertEvent(ctx, incidentsql.InsertEventParams{ID: db.NewID(), IncidentID: incidentID, At: at, Kind: kind,
		Text: text, System: system, CreatedBy: optionalMember(actor.MemberID)})
}

// AddEvent aggiunge una voce alla timeline (incident.manage).
func (s *Service) AddEvent(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, at, kind, text string) (*IncidentView, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.resolveTyped(ctx, tx, actor, ref, IncidentType)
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
	t, err := parseTime("at", at)
	if err != nil {
		return nil, err
	}
	if t == nil {
		n := s.now()
		t = &n
	}
	if t.After(s.now().Add(5 * time.Minute)) {
		return nil, engine.InvalidCode("validation.risk.timeline_future", "at", "un evento della timeline non può essere nel futuro")
	}
	if err := addEvent(ctx, tx, actor, el.ID, *t, kind, text, false); err != nil {
		return nil, err
	}
	if kind == "contained" {
		if err := incidentsql.New(tx).MarkContained(ctx, incidentsql.MarkContainedParams{ID: el.ID, At: t}); err != nil {
			return nil, err
		}
	}
	if err := auditedPayload(ctx, tx, actor, "incident.event", IncidentType, el.ID, kindAudit{Kind: kind}); err != nil {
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

func (s *Service) incidentFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	r, err := loadIncident(ctx, tx, el.ID, false)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	setIncidentRowFacts(f, r, s.now())
	impacted, err := allTargetsOf(ctx, tx, RelImpacts, el.ID, true)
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
	assetCritical, err := q.AssetCritical(ctx, incidentsql.AssetCriticalParams{Impacts: RelImpacts, IncidentID: el.ID})
	if err != nil {
		return err
	}
	f.Set("critical_function", critical || assetCritical)
	f.Set("applications", apps...)
	maxCrit, err := q.MaxCriticality(ctx, incidentsql.MaxCriticalityParams{Impacts: RelImpacts, IncidentID: el.ID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if maxCrit != nil {
		f.Set("max_criticality", critNames[*maxCrit], *maxCrit)
	}
	var positive []any
	for k, res := range r.Classification {
		if res.Positive {
			positive = append(positive, k, res.Name)
		}
	}
	f.Set("major", r.Major)
	f.Set("classification", positive...)
	counts, err := q.IncidentCounters(ctx, incidentsql.IncidentCountersParams{IncidentID: el.ID, Corrective: RelCorrective})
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

// ---------------------------------------------------------------------------
// Classificazione

// CriterionResult è l'esito di un criterio.
type CriterionResult struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Met     bool   `json:"met"`
	Primary bool   `json:"primary,omitempty"`
}

// SchemeResult è l'esito di uno schema su un incidente.
type SchemeResult struct {
	Key       string            `json:"key"`
	Name      string            `json:"name"`
	Outcome   string            `json:"outcome"`
	Positive  bool              `json:"positive"`
	Criteria  []CriterionResult `json:"criteria"`
	Reference string            `json:"reference,omitempty"`
	At        time.Time         `json:"at"`
}

func evalScheme(sc Scheme, base engine.Facts) SchemeResult {
	f := engine.Facts{}
	for k, v := range base {
		f[k] = v
	}
	res := SchemeResult{Key: sc.Key, Name: sc.Name, Reference: sc.Reference, Criteria: []CriterionResult{}}
	met, prim, sec := 0, 0, 0
	for _, c := range sc.Criteria {
		cond, err := engine.ParseCondition(c.Condition)
		ok := err == nil && cond.Eval(base)
		f.Set("criterion."+c.Key, ok)
		res.Criteria = append(res.Criteria, CriterionResult{Key: c.Key, Name: c.Name, Met: ok, Primary: c.Primary})
		if ok {
			met++
			if c.Primary {
				prim++
			} else {
				sec++
			}
		}
	}
	f.Set("criteria_met", met)
	f.Set("primary_criteria", prim)
	f.Set("secondary_criteria", sec)
	when, err := engine.ParseCondition(sc.When)
	res.Positive = err == nil && when.Eval(f)
	res.Outcome = "non " + sc.OutcomeName
	if res.Positive {
		res.Outcome = sc.OutcomeName
	}
	return res
}

// Classification è l'esito della classificazione: uno per schema attivo.
type Classification struct {
	Results []SchemeResult `json:"results"`
	Major   bool           `json:"major"`
	// Created: notifiche generate da questa classificazione.
	Created int `json:"created"`
}

// Classify applica gli schemi all'incidente. Con dryRun restituisce l'esito senza salvarlo
// (anteprima); altrimenti salva, segna la classificazione nella timeline e genera le
// notifiche degli schemi con esito positivo (incident.manage).
func (s *Service) Classify(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, dryRun bool) (*Classification, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.resolveTyped(ctx, tx, actor, ref, IncidentType)
	if err != nil {
		return nil, err
	}
	if dryRun {
		return s.evaluate(ctx, tx, el)
	}
	return s.classify(ctx, tx, actor, el.ID, false)
}

func (s *Service) evaluate(ctx context.Context, tx pgx.Tx, el *engine.Element) (*Classification, error) {
	facts, err := s.eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	schemes, err := s.Schemes(ctx, tx, true)
	if err != nil {
		return nil, err
	}
	out := &Classification{Results: []SchemeResult{}}
	now := s.now()
	for _, sc := range schemes {
		res := evalScheme(sc, facts)
		res.At = now
		out.Results = append(out.Results, res)
		out.Major = out.Major || res.Positive
	}
	return out, nil
}

// classify salva la classificazione e allinea le notifiche. again = riclassificazione dopo
// una modifica (nella timeline solo se l'esito cambia).
func (s *Service) classify(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, again bool) (*Classification, error) {
	el, err := s.eng.Get(ctx, tx, reader(actor.MemberID), id)
	if err != nil {
		return nil, err
	}
	prev, err := loadIncident(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	c, err := s.evaluate(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	stored := map[string]SchemeResult{}
	for _, r := range c.Results {
		stored[r.Key] = r
	}
	raw, _ := json.Marshal(stored)
	now := s.now()
	if err := incidentsql.New(tx).SaveClassification(ctx, incidentsql.SaveClassificationParams{ID: id, Classification: raw, Major: c.Major, At: &now}); err != nil {
		return nil, err
	}
	if prev.ClassifiedAt == nil {
		prev.ClassifiedAt = &now
	}
	changed := classificationChanged(prev, c, again)
	summary, err := s.classifySchemes(ctx, tx, actor, id, prev, c, stored)
	if err != nil {
		return nil, err
	}
	if changed {
		if err := addEvent(ctx, tx, actor, id, now, "classified", strings.Join(summary, " · "), true); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "incident", "classified", classifiedActivity{Major: c.Major, Summary: strings.Join(summary, " · ")}, nil); err != nil {
			return nil, err
		}
	}
	if err := auditedPayload(ctx, tx, actor, "incident.classify", IncidentType, id, classifyAudit{Major: c.Major, Notifications: c.Created}); err != nil {
		return nil, err
	}
	return c, nil
}

// ensureNotifications crea le notifiche dello schema che mancano (o riattiva quelle chiuse
// da una riclassificazione) e ne calcola le scadenze. Restituisce quante sono nuove.
func (s *Service) ensureNotifications(ctx context.Context, tx pgx.Tx, actor engine.Actor, inc *incidentRow, sc Scheme) (int, error) {
	created := 0
	for i, st := range sc.Stages {
		rule, _ := json.Marshal(st)
		payload, _ := json.Marshal(noticePayload{Hint: st.Hint, Reference: sc.Reference})
		inserted, err := incidentsql.New(tx).EnsureNotification(ctx, incidentsql.EnsureNotificationParams{ID: db.NewID(), IncidentID: inc.ID,
			SchemeKey: &sc.Key, SchemeName: &sc.Name, StageKey: &st.Key, StageName: &st.Name, Ordinal: i + 1, DueRule: rule, Payload: payload})
		if err != nil {
			return 0, err
		}
		if inserted {
			created++
		}
	}
	if created > 0 {
		if err := addEvent(ctx, tx, actor, inc.ID, s.now(), "notification", fmt.Sprintf("%s: %d notifiche da preparare", sc.Name, created), true); err != nil {
			return 0, err
		}
	}
	return created, s.recomputeDue(ctx, tx, inc.ID)
}

// recomputeDue ricalcola le scadenze delle notifiche non inviate di un incidente: ogni
// termine parte dalla rilevazione, dalla classificazione o dall'invio di una tappa
// precedente; vale il primo. Se manca il punto di partenza (tappa precedente non inviata)
// la scadenza resta vuota.
func (s *Service) recomputeDue(ctx context.Context, tx pgx.Tx, incidentID string) error {
	inc, err := loadIncident(ctx, tx, incidentID, false)
	if err != nil {
		return err
	}
	list, err := notificationsOf(ctx, tx, incidentID)
	if err != nil {
		return err
	}
	submitted := map[string]time.Time{}
	for _, n := range list {
		if n.SubmittedAt != nil {
			submitted[n.SchemeKey+"/"+n.StageKey] = *n.SubmittedAt
		}
	}
	for _, n := range list {
		if n.Status == "submitted" || n.Status == "not_required" || n.rule == nil {
			continue
		}
		var due *time.Time
		for _, d := range n.rule.Due {
			var from *time.Time
			switch {
			case d.From == "detected":
				from = &inc.DetectedAt
			case d.From == "classified":
				from = inc.ClassifiedAt
			case strings.HasPrefix(d.From, "stage:"):
				if t, ok := submitted[n.SchemeKey+"/"+strings.TrimPrefix(d.From, "stage:")]; ok {
					from = &t
				}
			}
			if from == nil {
				continue
			}
			t := from.Add(d.duration())
			if due == nil || t.Before(*due) {
				due = &t
			}
		}
		if err := incidentsql.New(tx).SetNotificationDueAt(ctx, incidentsql.SetNotificationDueAtParams{ID: n.ID, DueAt: due}); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Notifiche normative

// Notification è una notifica normativa di un incidente.
type Notification struct {
	ID          string     `json:"id"`
	IncidentID  string     `json:"incident_id"`
	IncidentKey string     `json:"incident_key"`
	Incident    string     `json:"incident"`
	SchemeKey   string     `json:"scheme_key"`
	SchemeName  string     `json:"scheme_name"`
	StageKey    string     `json:"stage_key"`
	StageName   string     `json:"stage_name"`
	Ordinal     int        `json:"ordinal"`
	Status      string     `json:"status"`
	DueAt       *time.Time `json:"due_at"`
	Content     string     `json:"content"`
	Hint        string     `json:"hint"`
	Reference   *string    `json:"reference"`
	Channel     *string    `json:"channel"`
	Note        *string    `json:"note"`
	SubmittedAt *time.Time `json:"submitted_at"`
	SubmittedBy *string    `json:"submitted_by"`
	// Seconds: secondi alla scadenza (negativi = scaduta), al momento della lettura.
	Seconds *int64 `json:"seconds_left"`
	rule    *Stage
}

func notificationsOf(ctx context.Context, tx pgx.Tx, incidentID string) ([]Notification, error) {
	return notificationsAt(ctx, tx, incidentID, time.Now())
}

// notificationsAt legge le notifiche dell'incidente e ne calcola i secondi mancanti rispetto a now.
func notificationsAt(ctx context.Context, tx pgx.Tx, incidentID string, now time.Time) ([]Notification, error) {
	rows, err := incidentsql.New(tx).NotificationsOfIncident(ctx, incidentID)
	if err != nil {
		return nil, err
	}
	return notificationsFrom(rows, now)
}

func (s *Service) notification(ctx context.Context, tx pgx.Tx, id string, lock bool) (*Notification, error) {
	q := incidentsql.New(tx)
	var rec incidentsql.GetNotificationRow
	var err error
	if lock {
		var locked incidentsql.LockNotificationRow
		locked, err = q.LockNotification(ctx, id)
		rec = incidentsql.GetNotificationRow(locked)
	} else {
		rec, err = q.GetNotification(ctx, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	n, err := notificationRecord(rec).notification(s.now())
	return &n, err
}

// NotificationInput modifica una notifica: contenuto (bozza), invio registrato, non dovuta.
type NotificationInput struct {
	Content     *string `json:"content"`
	SubmittedAt *string `json:"submitted_at"`
	Reference   *string `json:"reference"`
	Channel     *string `json:"channel"`
	Note        *string `json:"note"`
}

// SaveDraft salva il contenuto della notifica come bozza (incident.manage). Se la notifica ha
// già una storia di bozze (iniziata da una bozza dell'assistente, notification_drafts.go), anche
// questa diventa una versione, scritta dalla persona.
func (s *Service) SaveDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotificationInput) (*Notification, error) {
	n, err := s.saveDraft(ctx, tx, actor, id, in)
	if err != nil {
		return nil, err
	}
	if ok, err := hasDraftVersions(ctx, tx, n.ID); err != nil {
		return nil, err
	} else if ok {
		if _, err := s.addDraftVersion(ctx, tx, actor, n, nil, DraftByPerson); err != nil {
			return nil, err
		}
	}
	return n, nil
}

func (s *Service) saveDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotificationInput) (*Notification, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	n, err := s.notification(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if n.Status == "submitted" {
		return nil, engine.InvalidCode("validation.risk.notification_sent_locked", "status", "la notifica è già stata inviata: il contenuto resta quello inviato")
	}
	content := strings.TrimSpace(sqlval.Deref(in.Content))
	if len(content) > 50000 {
		return nil, engine.InvalidCode("validation.risk.text_too_long", "content", "contenuto troppo lungo")
	}
	if err := incidentsql.New(tx).SaveNotificationDraft(ctx, incidentsql.SaveNotificationDraftParams{ID: n.ID, Content: content}); err != nil {
		return nil, err
	}
	if err := auditedPayload(ctx, tx, actor, "regulatory_notification.draft", "regulatory_notification", n.ID, notificationAudit{Incident: n.IncidentID, Stage: n.StageKey}); err != nil {
		return nil, err
	}
	return s.notification(ctx, tx, n.ID, false)
}

// Submit registra l'invio fatto fuori da Regia (incident.manage): data e ora, riferimento
// (protocollo), canale. Le scadenze delle tappe successive partono da qui.
func (s *Service) Submit(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotificationInput) (*Notification, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	n, err := s.notification(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if n.Status == "submitted" {
		return nil, engine.InvalidCode("validation.risk.send_already_recorded", "status", "invio già registrato")
	}
	at, err := parseTime("submitted_at", sqlval.Deref(in.SubmittedAt))
	if err != nil {
		return nil, err
	}
	if at == nil {
		t := s.now()
		at = &t
	}
	if at.After(s.now().Add(5 * time.Minute)) {
		return nil, engine.InvalidCode("validation.risk.sent_future", "submitted_at", "l'invio non può essere nel futuro")
	}
	content := n.Content
	if in.Content != nil {
		content = strings.TrimSpace(*in.Content)
	}
	if content == "" {
		return nil, engine.InvalidCode("validation.risk.content_before_send", "content", "scrivi il contenuto inviato prima di registrare l'invio")
	}
	ref, ch := strings.TrimSpace(sqlval.Deref(in.Reference)), strings.TrimSpace(sqlval.Deref(in.Channel))
	if len(ref) > 200 || len(ch) > 200 {
		return nil, engine.InvalidCode("validation.risk.reference_channel_too_long", "reference", "riferimento o canale troppo lunghi")
	}
	if err := incidentsql.New(tx).SubmitNotification(ctx, incidentsql.SubmitNotificationParams{ID: n.ID, Content: content, SubmittedAt: at,
		SubmittedBy: optionalMember(actor.MemberID), Reference: ref, Channel: ch, Note: strings.TrimSpace(sqlval.Deref(in.Note))}); err != nil {
		return nil, err
	}
	late := ""
	if n.DueAt != nil && at.After(*n.DueAt) {
		late = " (oltre la scadenza)"
	}
	text := fmt.Sprintf("%s · %s inviata%s", n.SchemeName, n.StageName, late)
	if ref != "" {
		text += ", riferimento " + ref
	}
	if err := addEvent(ctx, tx, actor, n.IncidentID, *at, "notification", text, true); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, n.IncidentID, actor.MemberID, "notification", "submitted", notificationStage{Scheme: n.SchemeName, Stage: n.StageName}, nil); err != nil {
		return nil, err
	}
	if err := s.recomputeDue(ctx, tx, n.IncidentID); err != nil {
		return nil, err
	}
	if err := auditedPayload(ctx, tx, actor, "regulatory_notification.submit", "regulatory_notification", n.ID,
		submitAudit{notificationAudit{Incident: n.IncidentID, Stage: n.StageKey}, late != ""}); err != nil {
		return nil, err
	}
	return s.notification(ctx, tx, n.ID, false)
}

// NotRequired dichiara la notifica non dovuta, con la motivazione (incident.manage).
func (s *Service) NotRequired(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotificationInput) (*Notification, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	n, err := s.notification(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if n.Status == "submitted" {
		return nil, engine.InvalidCode("validation.risk.notification_already_sent", "status", "la notifica è già stata inviata")
	}
	note := strings.TrimSpace(sqlval.Deref(in.Note))
	if note == "" || len(note) > 2000 {
		return nil, engine.InvalidCode("validation.risk.waive_reason", "note", "spiega perché la notifica non è dovuta")
	}
	if err := incidentsql.New(tx).WaiveNotification(ctx, incidentsql.WaiveNotificationParams{ID: n.ID, Note: &note}); err != nil {
		return nil, err
	}
	if err := addEvent(ctx, tx, actor, n.IncidentID, s.now(), "notification", n.SchemeName+" · "+n.StageName+": non dovuta. "+note, true); err != nil {
		return nil, err
	}
	if err := auditedPayload(ctx, tx, actor, "regulatory_notification.not_required", "regulatory_notification", n.ID, notificationAudit{Incident: n.IncidentID, Stage: n.StageKey}); err != nil {
		return nil, err
	}
	return s.notification(ctx, tx, n.ID, false)
}

// OpenNotificationsFor è OpenNotifications per una persona: serve la lettura degli incidenti (incident.read).
func (s *Service) OpenNotificationsFor(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Notification, error) {
	if err := requireType(actor, IncidentType); err != nil {
		return nil, err
	}
	return s.OpenNotifications(ctx, tx)
}

// OpenNotifications elenca le notifiche da inviare di tutti gli incidenti, per scadenza.
func (s *Service) OpenNotifications(ctx context.Context, tx pgx.Tx) ([]Notification, error) {
	rows, err := incidentsql.New(tx).OpenNotifications(ctx)
	if err != nil {
		return nil, err
	}
	return notificationsFrom(rows, s.now())
}

// ---------------------------------------------------------------------------
// Postmortem e azioni correttive

// SavePostmortem salva il postmortem (incident.manage).
func (s *Service) SavePostmortem(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, pm Postmortem) (*IncidentView, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.resolveTyped(ctx, tx, actor, ref, IncidentType)
	if err != nil {
		return nil, err
	}
	pm.Summary, pm.RootCause, pm.Lessons = strings.TrimSpace(pm.Summary), strings.TrimSpace(pm.RootCause), strings.TrimSpace(pm.Lessons)
	if pm.Summary == "" {
		return nil, engine.Required("summary", "il riepilogo del postmortem è obbligatorio")
	}
	if len(pm.Summary)+len(pm.RootCause)+len(pm.Lessons) > 50000 {
		return nil, engine.InvalidCode("validation.risk.text_too_long", "summary", "postmortem troppo lungo")
	}
	raw, _ := json.Marshal(pm)
	if err := incidentsql.New(tx).SavePostmortem(ctx, incidentsql.SavePostmortemParams{ID: el.ID, Postmortem: raw, By: optionalMember(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "incident", "postmortem", struct {
		Saved bool `json:"saved"`
	}{true}, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "incident.postmortem", IncidentType, el.ID, nil); err != nil {
		return nil, err
	}
	return s.IncidentView(ctx, tx, actor, el.ID)
}

// ActionInput crea un'azione correttiva.
type ActionInput struct {
	Title      string `json:"title"`
	Body       string `json:"body_text"`
	AssigneeID string `json:"assignee_id"`
	TeamID     string `json:"team_id"` // vuoto = nello spazio degli incidenti
	Due        string `json:"due"`
}

// AddAction crea un task collegato all'incidente (incident.manage): nello spazio del team
// indicato (così compare nella sua board) oppure nello spazio degli incidenti.
func (s *Service) AddAction(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ActionInput) (*IncidentView, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.resolveTyped(ctx, tx, actor, ref, IncidentType)
	if err != nil {
		return nil, err
	}
	if ok, err := typeExists(ctx, tx, TaskType); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.Required("type", "le azioni correttive sono task: serve il work management")
	}
	space := IncidentSpace
	if strings.TrimSpace(in.TeamID) != "" {
		sp, err := incidentsql.New(tx).TeamSpace(ctx, strings.TrimSpace(in.TeamID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
		}
		if err != nil {
			return nil, err
		}
		if sp == "" {
			return nil, engine.InvalidCode("validation.risk.team_no_workspace", "team_id", "il team non ha uno spazio di lavoro")
		}
		space = sp
	}
	due, err := parseDate("due", in.Due)
	if err != nil {
		return nil, err
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		body = "Azione correttiva dell'incidente " + el.Key + "."
	}
	sys := actor
	sys.Permissions = append(slices.Clone(actor.Permissions), rbac.ElementWrite)
	task, err := s.eng.Create(ctx, tx, sys, engine.CreateInput{SpaceKey: space, TypeKey: TaskType, Title: in.Title, BodyText: body, AssigneeID: strings.TrimSpace(in.AssigneeID)})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.member_not_found", "assignee_id", "membro inesistente")
		}
		return nil, err
	}
	if due != nil {
		if err := incidentsql.New(tx).SetElementDue(ctx, incidentsql.SetElementDueParams{ID: task.ID, DueAt: due}); err != nil {
			return nil, err
		}
	}
	if _, err := relate(ctx, tx, actor, RelCorrective, task.ID, el.ID); err != nil {
		return nil, err
	}
	if err := addEvent(ctx, tx, actor, el.ID, s.now(), "action", "Azione correttiva "+task.Key+": "+task.Title, true); err != nil {
		return nil, err
	}
	if err := auditedPayload(ctx, tx, actor, "incident.action", IncidentType, el.ID, taskAudit{Task: task.ID}); err != nil {
		return nil, err
	}
	return s.IncidentView(ctx, tx, actor, el.ID)
}

// ActionRef è un'azione correttiva con assegnatario e scadenza.
type ActionRef struct {
	Ref
	Assignee *string `json:"assignee"`
	Due      *string `json:"due"`
}

func correctiveActions(ctx context.Context, tx pgx.Tx, incidentID string) ([]ActionRef, error) {
	rows, err := incidentsql.New(tx).CorrectiveActions(ctx, incidentsql.CorrectiveActionsParams{Corrective: RelCorrective, IncidentID: incidentID})
	if err != nil {
		return nil, err
	}
	out := make([]ActionRef, 0, len(rows))
	for _, r := range rows {
		out = append(out, ActionRef{Ref: Ref{ID: r.ID, Key: r.Key, Title: r.Title, Type: r.Type, TypeName: r.TypeName, State: r.State,
			StateCat: r.StateCat, Critical: r.Critical}, Assignee: r.Assignee, Due: dateStr(r.DueAt)})
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Azione incident_stage

func (s *Service) actionIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != IncidentType {
		return "incident_stage vale solo sugli incidenti", nil
	}
	r, err := loadIncident(ctx, tx, el.ID, true)
	if errors.Is(err, engine.ErrNotFound) {
		return "", engine.ErrNoEffect
	}
	if err != nil {
		return "", err
	}
	switch a.Ref {
	case "detected":
		has, err := incidentsql.New(tx).HasDetectedEvent(ctx, el.ID)
		if err != nil {
			return "", err
		}
		if has {
			return "", engine.ErrNoEffect
		}
		if err := addEvent(ctx, tx, actor, el.ID, r.DetectedAt, "detected", "Incidente rilevato", true); err != nil {
			return "", err
		}
		return "", engine.ErrNoEffect
	case "classified":
		c, err := s.classify(ctx, tx, actor, el.ID, false)
		if err != nil {
			return "", err
		}
		var pos []string
		for _, res := range c.Results {
			if res.Positive {
				pos = append(pos, res.Name)
			}
		}
		if len(pos) == 0 {
			return "nessuno schema con esito positivo", nil
		}
		return fmt.Sprintf("%s: %d notifiche da preparare", strings.Join(pos, ", "), c.Created), nil
	case "resolved":
		now := s.now()
		if err := incidentsql.New(tx).MarkResolved(ctx, incidentsql.MarkResolvedParams{ID: el.ID, At: &now}); err != nil {
			return "", err
		}
		if r.ResolvedAt == nil {
			if err := addEvent(ctx, tx, actor, el.ID, s.now(), "resolved", "Servizio ripristinato", true); err != nil {
				return "", err
			}
		}
		return "", engine.ErrNoEffect
	case "closed":
		if err := addEvent(ctx, tx, actor, el.ID, s.now(), "closed", "Incidente chiuso", true); err != nil {
			return "", err
		}
		return "", engine.ErrNoEffect
	}
	return "stadio " + a.Ref + " non ammesso", nil
}

// notifyIncident avvisa il responsabile e la gestione incidenti.
func (s *Service) notifyIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, payload any) error {
	members, groups, err := roleHolders(ctx, tx, id, RoleIncidentLead, RoleIncidentTeam)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRisk, ElementID: id, ActorID: actor.MemberID, Members: members, Groups: groups}, payload)
	return err
}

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
	CauseProvider   *Ref            `json:"cause_provider"`
	// PhaseMove: cosa è successo alla fase quando si è registrata la risoluzione (solo nella risposta di UpdateIncident).
	PhaseMove     *PhaseMove      `json:"phase_move,omitempty"`
	LeadID        *string         `json:"lead_id"`
	Lead          *string         `json:"lead"`
	Impacted      []Ref           `json:"impacted"`
	Risks         []Ref           `json:"risks"`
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
	el, err := s.resolveTyped(ctx, tx, actor, ref, IncidentType)
	if err != nil {
		return nil, err
	}
	r, err := loadIncident(ctx, tx, el.ID, false)
	if err != nil {
		return nil, err
	}
	v := &IncidentView{Element: el, Key: r.Key, DetectedAt: r.DetectedAt, ClassifiedAt: r.ClassifiedAt, ContainedAt: r.ContainedAt,
		ResolvedAt: r.ResolvedAt, DurationHours: r.durationHours(s.now()), Major: r.Major, Classification: []SchemeResult{},
		ClientsAffected: r.ClientsAffected, ClientsPct: r.ClientsPct, DowntimeMinutes: r.DowntimeMinutes, DataLoss: r.DataLoss,
		EconomicCents: r.EconomicCents, MemberStates: r.MemberStates, Reputational: r.Reputational, Recurring: r.Recurring, Cause: r.Cause,
		Postmortem: r.Postmortem, PostmortemAt: r.PostmortemAt, PostmortemBy: r.PostmortemBy,
		Options: IncidentOptions{DataLoss: dataLoss, Cause: causes}}
	if r.Cause != nil {
		v.CauseName = causes[*r.Cause]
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
	if v.LeadID, v.Lead, err = holderName(ctx, tx, el.ID, RoleIncidentLead); err != nil {
		return nil, err
	}
	if v.Impacted, err = targetsOf(ctx, tx, RelImpacts, el.ID, true); err != nil {
		return nil, err
	}
	if v.Risks, err = targetsOf(ctx, tx, RelMaterializes, el.ID, true); err != nil {
		return nil, err
	}
	if v.Events, err = events(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if v.Notifications, err = notificationsAt(ctx, tx, el.ID, s.now()); err != nil {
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
	manage := actor.Has(PermIncident)
	v.Can = IncidentCan{Manage: manage}
	return v, nil
}

func causeProviderRef(ctx context.Context, tx pgx.Tx, incidentID string) (*Ref, error) {
	rows, err := incidentsql.New(tx).CauseProvider(ctx, incidentID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	r := Ref(rows[0])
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

// Incidents elenca gli incidenti (element.read); open = solo quelli non chiusi.
func (s *Service) Incidents(ctx context.Context, tx pgx.Tx, actor engine.Actor, q string, open, major bool) ([]IncidentItem, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := incidentsql.New(tx).ListIncidents(ctx, incidentsql.ListIncidentsParams{Q: strings.TrimSpace(q), OpenOnly: open, MajorOnly: major,
		SeesAll: seesAll(actor, IncidentType), Member: optionalMember(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	list := make([]*incidentRow, 0, len(rows))
	for _, rec := range rows {
		r, err := incidentRecord(rec).row()
		if err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	notices, err := s.OpenNotifications(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := []IncidentItem{}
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
		imp, err := targetsOf(ctx, tx, RelImpacts, r.ID, true)
		if err != nil {
			return nil, err
		}
		for _, x := range imp {
			it.Impacted = append(it.Impacted, x.Title)
		}
		out = append(out, it)
	}
	return out, nil
}

// PreviewScheme valida uno schema (anche non salvato) e, se c'è un incidente, ne mostra
// l'esito sui suoi fatti: serve all'anteprima nella configurazione.
func (s *Service) PreviewScheme(ctx context.Context, tx pgx.Tx, actor engine.Actor, sc Scheme, incidentRef string) (*SchemeResult, error) {
	if !canConfigureSchemes(actor) {
		return nil, engine.ErrForbidden
	}
	if err := sc.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(incidentRef) == "" {
		return nil, nil
	}
	el, err := s.resolveTyped(ctx, tx, actor, incidentRef, IncidentType)
	if err != nil {
		return nil, err
	}
	facts, err := s.eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	res := evalScheme(sc, facts)
	res.At = s.now()
	return &res, nil
}

// detectionTime ricava il momento di rilevazione (adesso se manca) e rifiuta quello nel futuro.
func (s *Service) detectionTime(in IncidentInput) (*time.Time, error) {
	detected, err := parseTime("detected_at", sqlval.Deref(in.DetectedAt))
	if err != nil {
		return nil, err
	}
	if detected == nil {
		n := s.now()
		detected = &n
	}
	if detected.After(s.now().Add(5 * time.Minute)) {
		return nil, engine.InvalidCode("validation.risk.detected_future", "detected_at", "la rilevazione non può essere nel futuro")
	}
	return detected, nil
}

// recordMilestoneEvents scrive in cronologia contenimento e ripristino se il momento è nuovo o cambiato.
func recordMilestoneEvents(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in IncidentInput, cur *incidentRow) error {
	for _, t := range []struct {
		v    *string
		prev *time.Time
		kind string
		text string
	}{{in.ContainedAt, cur.ContainedAt, "contained", "Incidente contenuto"}, {in.ResolvedAt, cur.ResolvedAt, "resolved", "Servizio ripristinato"}} {
		if at, _ := parseTime("", sqlval.Deref(t.v)); at != nil && (t.prev == nil || !t.prev.Equal(*at)) {
			if err := addEvent(ctx, tx, actor, id, *at, t.kind, t.text, true); err != nil {
				return err
			}
		}
	}
	return nil
}

// classificationChanged dice se l'esito è cambiato rispetto alla classificazione precedente.
func classificationChanged(prev *incidentRow, c *Classification, again bool) bool {
	changed := !again || prev.Major != c.Major
	for _, r := range c.Results {
		if p, ok := prev.Classification[r.Key]; !ok || p.Positive != r.Positive {
			changed = true
		}
	}
	return changed
}

// classifySchemes crea le notifiche degli schemi positivi, libera quelle degli altri e restituisce il riepilogo per schema.
func (s *Service) classifySchemes(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, prev *incidentRow, c *Classification, stored map[string]SchemeResult) ([]string, error) {
	schemes, err := s.Schemes(ctx, tx, true)
	if err != nil {
		return nil, err
	}
	var summary []string
	for _, sc := range schemes {
		res := stored[sc.Key]
		summary = append(summary, sc.Name+": "+res.Outcome)
		if res.Positive {
			n, err := s.ensureNotifications(ctx, tx, actor, prev, sc)
			if err != nil {
				return nil, err
			}
			c.Created += n
			if n > 0 {
				if err := s.notifyIncident(ctx, tx, actor, id, classifiedNotice{Event: "incident_classified", Scheme: sc.Name, Outcome: sc.OutcomeName}); err != nil {
					return nil, err
				}
			}
		} else if err := incidentsql.New(tx).ReleaseNotRequired(ctx, incidentsql.ReleaseNotRequiredParams{IncidentID: id, SchemeKey: &sc.Key}); err != nil {
			return nil, err
		}
	}
	return summary, nil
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
		loss = append(loss, dataLoss[d], d)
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
		f.Set("cause", causes[*r.Cause], *r.Cause)
	}
}
