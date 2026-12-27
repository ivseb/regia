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
	"regia/internal/modules/changemodel"
	"regia/internal/modules/privacy"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Incidenti: criteri di impatto, timeline, applicazioni impattate, classificazione con gli
// schemi del tenant, notifiche normative con scadenze, postmortem e azioni correttive.

// DataLoss sono i tipi di perdita di dati, con il nome mostrato.
var DataLoss = map[string]string{"availability": "disponibilità", "integrity": "integrità", "confidentiality": "riservatezza", "authenticity": "autenticità"}

// Causes sono le cause di un incidente, con il nome mostrato.
var Causes = map[string]string{"cyber": "attacco informatico", "process": "errore di processo", "system": "guasto di sistema", "external": "evento esterno", "human": "errore umano", "provider": "fornitore terzo"}
var eventKinds = []string{"detected", "classified", "contained", "resolved", "update", "communication", "decision", "notification", "action", "closed"}

// CauseCodes sono i valori proposti per il fatto «cause»; il fatto porta anche il nome italiano,
// così le condizioni già scritte con il nome continuano a valere.
func CauseCodes() []string {
	out := make([]string, 0, len(Causes))
	for k := range Causes {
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
	// UnitID: l'unità che ne risponde. Si legge solo alla creazione; poi si cambia dalla condivisione della scheda.
	UnitID          string   `json:"unit_id"`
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

// ParseTime legge un istante; il campo serve al messaggio d'errore.
func ParseTime(field, v string) (*time.Time, error) {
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
			k, ok := normFrom(DataLoss, d)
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
		k, ok := normFrom(Causes, *in.Cause)
		if !ok {
			return engine.InvalidValue("cause", "causa non ammessa")
		}
		in.Cause = &k
	}
	return nil
}

// CanReport: chi crea elementi può segnalare un incidente; chi gestisce gli incidenti anche, e chi
// ha «Segnalare rischi e incidenti» (risk.report, il ruolo «Sicurezza operativa»).
func CanReport(actor engine.Actor) bool {
	return actor.Has(rbac.ElementWrite) || actor.Has(core.PermIncident) || actor.Has(rbac.RiskReport)
}

// CanReportRisk: chi può segnalare un rischio (titolo, valutazione inerente, cosa è esposto).
func CanReportRisk(actor engine.Actor) bool {
	return actor.Has(core.PermAdmin) || actor.Has(rbac.ElementWrite) || actor.Has(rbac.RiskReport)
}

// CreateIncident registra un incidente (element.write o incident.manage).
func (s *Service) CreateIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, in IncidentInput) (*IncidentView, error) {
	if !CanReport(actor) {
		return nil, engine.ErrForbidden
	}
	if ok, err := core.TypeExists(ctx, tx, core.IncidentType); err != nil {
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
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: core.IncidentSpace, TypeKey: core.IncidentType, Title: *in.Title,
		BodyText: sqlval.Deref(in.Description), UnitID: in.UnitID, DeferStart: true})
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
	if lead == "" && actor.Has(core.PermIncident) {
		lead = actor.MemberID
	}
	if err := core.SetOwner(ctx, tx, actor, el.ID, core.RoleIncidentLead, lead); err != nil {
		return nil, err
	}
	for _, t := range in.Impacted {
		if err := s.linkImpacted(ctx, tx, actor, el.ID, t); err != nil {
			return nil, err
		}
	}
	if _, err := s.Eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := AuditedPayload(ctx, tx, actor, "incident.create", core.IncidentType, el.ID, incidentCreatedAudit{DetectedAt: detected.Format(time.RFC3339)}); err != nil {
		return nil, err
	}
	// Dati personali colpiti: il DPO lo sa subito, con la scadenza del Garante.
	if err := privacy.AlertDPO(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	return s.IncidentView(ctx, tx, actor, el.ID)
}

// detectionTime ricava il momento di rilevazione (adesso se manca) e rifiuta quello nel futuro.
func (s *Service) detectionTime(in IncidentInput) (*time.Time, error) {
	detected, err := ParseTime("detected_at", sqlval.Deref(in.DetectedAt))
	if err != nil {
		return nil, err
	}
	if detected == nil {
		n := s.NowUTC()
		detected = &n
	}
	if detected.After(s.NowUTC().Add(5 * time.Minute)) {
		return nil, engine.InvalidCode("validation.risk.detected_future", "detected_at", "la rilevazione non può essere nel futuro")
	}
	return detected, nil
}

func (s *Service) writeIncident(ctx context.Context, tx pgx.Tx, id string, in IncidentInput) error {
	detected, err := ParseTime("detected_at", sqlval.Deref(in.DetectedAt))
	if err != nil {
		return err
	}
	contained, err := ParseTime("contained_at", sqlval.Deref(in.ContainedAt))
	if err != nil {
		return err
	}
	resolved, err := ParseTime("resolved_at", sqlval.Deref(in.ResolvedAt))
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
	p, err := s.ResolveTyped(ctx, tx, actor, ref, core.ProviderType)
	if errors.Is(err, engine.ErrNotFound) {
		return engine.NotFound("cause_provider", "provider", "fornitore %q inesistente", ref)
	}
	if err != nil {
		return err
	}
	return q.SetCauseProvider(ctx, incidentsql.SetCauseProviderParams{ID: id, ProviderID: &p.ID})
}

// recordMilestoneEvents scrive in cronologia contenimento e ripristino se il momento è nuovo o cambiato.
func recordMilestoneEvents(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in IncidentInput, cur *incidentRow) error {
	for _, t := range []struct {
		v    *string
		prev *time.Time
		kind string
		text string
	}{{in.ContainedAt, cur.ContainedAt, "contained", "Incidente contenuto"}, {in.ResolvedAt, cur.ResolvedAt, "resolved", "Servizio ripristinato"}} {
		if at, _ := ParseTime("", sqlval.Deref(t.v)); at != nil && (t.prev == nil || !t.prev.Equal(*at)) {
			if err := AddEvent(ctx, tx, actor, id, *at, t.kind, t.text, true); err != nil {
				return err
			}
		}
	}
	return nil
}

// UpdateIncident modifica criteri e momenti dell'incidente (incident.manage). Se è già
// classificato, la classificazione si ripete: un incidente può diventare grave dopo.
func (s *Service) UpdateIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in IncidentInput) (*IncidentView, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.IncidentType)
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
		if _, err := s.Eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Title: in.Title, BodyText: in.Description}); err != nil {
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
		if err := core.ChangeOwner(ctx, tx, actor, el.ID, core.RoleIncidentLead, *in.LeadID); err != nil {
			return nil, err
		}
	}
	if err := recordMilestoneEvents(ctx, tx, actor, el.ID, in, cur); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "incident.update", core.IncidentType, el.ID, nil); err != nil {
		return nil, err
	}
	if cur.ClassifiedAt != nil {
		if _, err := s.classify(ctx, tx, actor, el.ID, true); err != nil {
			return nil, err
		}
	}
	var move *PhaseMove
	if at, _ := ParseTime("", sqlval.Deref(in.ResolvedAt)); at != nil && cur.ResolvedAt == nil {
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
	el, err := s.Eng.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	target, err := s.Eng.EntryPhaseWithAction(ctx, tx, el, core.ActionIncident, "resolved")
	if err != nil {
		return nil, err
	}
	if target != "" {
		beyond, err := s.Eng.AtOrBeyondPhase(ctx, tx, el, target)
		if err != nil || beyond {
			return nil, err
		}
	} else if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return nil, nil
	}
	avail, err := s.Eng.Available(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if target != "" {
		for _, t := range avail {
			if strings.EqualFold(t.To, target) && len(t.Blocked) == 0 && (!t.CommentRequired) {
				if _, err := s.Eng.Transition(ctx, tx, actor, el.ID, t.To, "", engine.TransitionOpts{}); err != nil {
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
	t, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(target))
	if errors.Is(err, engine.ErrNotFound) {
		return engine.NotFound("target", "element", "elemento %q inesistente", target)
	}
	if err != nil {
		return err
	}
	switch t.TypeKey {
	case core.AppType, core.AssetType:
		_, err = core.Relate(ctx, tx, actor, core.RelImpacts, incidentID, t.ID)
	case core.RiskType:
		_, err = core.Relate(ctx, tx, actor, core.RelMaterializes, incidentID, t.ID)
	case changemodel.ChangeType:
		// L'incidente è stato causato da un change: se era standard, il suo modello riceve la proposta di revoca.
		if err = changemodel.EnsureRelation(ctx, tx); err != nil {
			return err
		}
		var added bool
		if added, err = core.Relate(ctx, tx, actor, changemodel.RelCausedByChange, incidentID, t.ID); err == nil && added && s.Models != nil {
			err = s.Models.OnIncidentLinked(ctx, tx, actor, incidentID, t.ID)
		}
	default:
		return engine.InvalidParams("validation.risk.incident_link_kind", "target", map[string]any{"kind": t.TypeName}, "un incidente si collega ad applicazioni, asset (servizi) o rischi (non a %s)", t.TypeName)
	}
	return err
}

// LinkIncident collega un'applicazione o un asset impattato, oppure un rischio che si è
// concretizzato (incident.manage). Se l'incidente è classificato si riclassifica.
func (s *Service) LinkIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string, remove bool) (*IncidentView, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.IncidentType)
	if err != nil {
		return nil, err
	}
	if remove {
		t, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(target))
		if err != nil {
			return nil, err
		}
		rel := core.RelImpacts
		switch t.TypeKey {
		case core.RiskType:
			rel = core.RelMaterializes
		case changemodel.ChangeType:
			rel = changemodel.RelCausedByChange
		}
		if err := core.Unrelate(ctx, tx, actor, rel, el.ID, t.ID); err != nil {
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
