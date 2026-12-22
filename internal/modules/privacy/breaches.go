package privacy

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/privacy/internal/privacysql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Violazioni dei dati personali (art. 33 GDPR, da verificare): non una tabella, ma gli incidenti
// esistenti che toccano dati personali. Due insiemi distinti: le «violazioni» sono solo gli incidenti
// che il DPO ha segnato come tali (e solo per queste corre l'orologio delle 72 ore); gli incidenti
// collegati a un trattamento o che colpiscono un'applicazione con dati personali, e che il DPO non ha
// ancora valutato, sono «da valutare», senza orologio. «Non è una violazione» registra il segno con
// personal = false: l'incidente esce dall'elenco e la valutazione resta. La notifica all'autorità è dovuta senza ingiustificato ritardo e, ove possibile, entro 72 ore da
// quando se ne è venuti a conoscenza: qui si conta dalla rilevazione dell'incidente.

// TreatmentRef è un trattamento citato da una violazione o da un'applicazione.
type TreatmentRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Breach è un incidente visto dal DPO.
type Breach struct {
	ID            string     `json:"id"`
	Key           string     `json:"key"`
	Title         string     `json:"title"`
	Phase         string     `json:"phase"`
	PhaseCategory string     `json:"phase_category"`
	Major         bool       `json:"major"`
	DetectedAt    time.Time  `json:"detected_at"`
	ResolvedAt    *time.Time `json:"resolved_at"`
	// Personal: il DPO l'ha segnato come violazione. ToAssess: tocca dati personali (trattamento o
	// applicazione) ma il DPO non l'ha ancora valutato. Source: manual (valutato dal DPO), treatment,
	// application, none.
	Personal bool   `json:"personal"`
	ToAssess bool   `json:"to_assess"`
	Source   string `json:"source"`
	Note     string `json:"note"`
	// DeadlineAt: rilevazione + 72 ore. HoursLeft è negativo a scadenza passata.
	DeadlineAt time.Time `json:"deadline_at"`
	HoursLeft  float64   `json:"hours_left"`
	// Status: open (da notificare), overdue (scaduta e non notificata), notified, notified_late,
	// not_required; to_assess (da valutare, senza orologio); none (valutato: non è una violazione).
	Status      string         `json:"status"`
	NotifiedAt  *time.Time     `json:"notified_at"`
	NotRequired bool           `json:"not_required"`
	Reason      string         `json:"not_required_reason"`
	Closed      bool           `json:"closed"`
	Application []AppRef       `json:"applications"`
	Treatments  []TreatmentRef `json:"treatments"`
}

// BreachInput segna un incidente come violazione (o toglie il segno) e indica i trattamenti coinvolti.
type BreachInput struct {
	Personal     bool     `json:"personal"`
	Note         string   `json:"note"`
	TreatmentIDs []string `json:"treatment_ids"`
}

// NotifyInput registra la notifica all'autorità: inviata (NotifiedAt vuoto = adesso), non dovuta con il motivo, oppure da azzerare.
type NotifyInput struct {
	NotifiedAt  string `json:"notified_at"`
	NotRequired bool   `json:"not_required"`
	Reason      string `json:"reason"`
	Clear       bool   `json:"clear"`
}

// Breaches elenca le violazioni segnate dal DPO e gli incidenti da valutare (privacy.read); all = tutti
// gli incidenti, per segnarne uno che i criteri non hanno riconosciuto. Prima le violazioni da
// notificare, per scadenza, poi quelle da valutare.
func (s *Service) Breaches(ctx context.Context, tx pgx.Tx, actor engine.Actor, all bool) ([]Breach, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	return s.breaches(ctx, tx, all, "")
}

func (s *Service) breaches(ctx context.Context, tx pgx.Tx, all bool, only string) ([]Breach, error) {
	q := privacysql.New(tx)
	rows, err := q.IncidentRows(ctx, only)
	if err != nil {
		return nil, err
	}
	list := make([]Breach, 0, len(rows))
	marks := make([]*bool, 0, len(rows))
	for _, r := range rows {
		b := Breach{ID: r.ID, Key: r.Ref, Title: r.Title, Phase: r.Phase, PhaseCategory: r.PhaseCategory, Major: r.IsMajor,
			DetectedAt: r.DetectedAt, ResolvedAt: r.ResolvedAt, Note: r.Note, NotifiedAt: r.NotifiedAt, NotRequired: r.NotRequired, Reason: r.NotRequiredReason}
		b.Closed = b.PhaseCategory == "done" || b.PhaseCategory == "cancelled"
		b.Application, b.Treatments = []AppRef{}, []TreatmentRef{}
		list, marks = append(list, b), append(marks, r.Personal)
	}
	if len(list) == 0 {
		return []Breach{}, nil
	}
	if err := attachBreachLinks(ctx, q, list); err != nil {
		return nil, err
	}
	now := s.now()
	out := []Breach{}
	for i := range list {
		b := list[i]
		classifyBreach(&b, marks[i])
		if !b.Personal && !b.ToAssess && !all && only == "" {
			continue
		}
		b.DeadlineAt = b.DetectedAt.Add(BreachHours * time.Hour)
		b.HoursLeft = b.DeadlineAt.Sub(now).Hours()
		b.Status = breachStatus(b)
		out = append(out, b)
	}
	sortBreaches(out)
	return out, nil
}

// attachBreachLinks aggiunge a ogni violazione le applicazioni e i trattamenti collegati all'incidente.
func attachBreachLinks(ctx context.Context, q *privacysql.Queries, list []Breach) error {
	idx := map[string]int{}
	ids := make([]string, len(list))
	for i, b := range list {
		idx[b.ID], ids[i] = i, b.ID
	}
	apps, err := q.IncidentApplications(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range apps {
		a := AppRef{ID: r.ID, Key: r.Ref, Name: r.Title, Classification: r.Classification}
		a.Personal, a.Credentials, a.Financial = dataKinds(a.Classification)
		list[idx[r.IncidentID]].Application = append(list[idx[r.IncidentID]].Application, a)
	}
	treatments, err := q.IncidentTreatments(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range treatments {
		list[idx[r.IncidentID]].Treatments = append(list[idx[r.IncidentID]].Treatments, TreatmentRef{ID: r.ID, Name: r.Name})
	}
	return nil
}

// classifyBreach decide se l'incidente riguarda dati personali: la scelta manuale vince, poi i trattamenti, poi le applicazioni.
func classifyBreach(b *Breach, mark *bool) {
	appPersonal := slices.ContainsFunc(b.Application, func(a AppRef) bool { return a.Personal })
	switch {
	case mark != nil:
		b.Personal, b.Source = *mark, "manual"
	case len(b.Treatments) > 0:
		b.ToAssess, b.Source = true, "treatment"
	case appPersonal:
		b.ToAssess, b.Source = true, "application"
	default:
		b.Source = "none"
	}
}

// breachStatus è lo stato della notifica al Garante, dalla scadenza (già calcolata in b) e dall'esito.
func breachStatus(b Breach) string {
	switch {
	case b.ToAssess:
		return "to_assess"
	case !b.Personal:
		return "none"
	case b.NotRequired:
		return "not_required"
	case b.NotifiedAt != nil && b.NotifiedAt.After(b.DeadlineAt):
		return "notified_late"
	case b.NotifiedAt != nil:
		return "notified"
	case b.HoursLeft < 0:
		return "overdue"
	}
	return "open"
}

// sortBreaches mette prima le violazioni personali, poi per stato, poi per scadenza o per data di rilevazione.
func sortBreaches(out []Breach) {
	rank := map[string]int{"overdue": 0, "open": 1, "notified_late": 2, "notified": 3, "not_required": 4, "to_assess": 5, "none": 6}
	slices.SortStableFunc(out, func(a, b Breach) int {
		if a.Personal != b.Personal {
			if a.Personal {
				return -1
			}
			return 1
		}
		if rank[a.Status] != rank[b.Status] {
			return rank[a.Status] - rank[b.Status]
		}
		if a.Status == "open" || a.Status == "overdue" {
			return a.DeadlineAt.Compare(b.DeadlineAt)
		}
		return b.DetectedAt.Compare(a.DetectedAt)
	})
}

// Breach legge una violazione (privacy.read), anche se non è ancora segnata come personale.
func (s *Service) Breach(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Breach, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if !isUUID(id) {
		return nil, engine.ErrNotFound
	}
	list, err := s.breaches(ctx, tx, true, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// SetBreach segna un incidente come violazione di dati personali (o ne toglie il segno) e ne collega i
// trattamenti (privacy.write).
func (s *Service) SetBreach(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in BreachInput) (*Breach, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if !isUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := checkElements(ctx, tx, "id", "element", []string{id}, "incident"); err != nil {
		return nil, engine.ErrNotFound
	}
	in.Note = strings.TrimSpace(in.Note)
	if err := checkLen("note", in.Note, 2000); err != nil {
		return nil, err
	}
	ids := uniq(in.TreatmentIDs)
	for _, t := range ids {
		if !isUUID(t) {
			return nil, engine.NotFound("treatment_ids", "", "trattamento non trovato")
		}
	}
	q := privacysql.New(tx)
	if len(ids) > 0 {
		n, err := q.CountTreatments(ctx, ids)
		if err != nil {
			return nil, err
		}
		if n != int64(len(ids)) {
			return nil, engine.NotFound("treatment_ids", "", "trattamento non trovato")
		}
	}
	if err := q.MarkIncident(ctx, privacysql.MarkIncidentParams{IncidentID: id, Personal: in.Personal, Note: in.Note, MarkedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := q.ClearIncidentTreatments(ctx, id); err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		if err := q.LinkIncidentTreatments(ctx, privacysql.LinkIncidentTreatmentsParams{IncidentID: id, TreatmentIds: ids}); err != nil {
			return nil, err
		}
	}
	if err := auditEv(ctx, tx, actor, "privacy.breach.mark", "incident", id, breachMarkAudit{Personal: in.Personal, Treatments: len(ids)}); err != nil {
		return nil, err
	}
	return s.Breach(ctx, tx, actor, id)
}

// NotifyBreach registra la notifica all'autorità di controllo, oppure che non è dovuta (con il motivo),
// oppure la azzera (privacy.write). Segna anche l'incidente come violazione di dati personali.
func (s *Service) NotifyBreach(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotifyInput) (*Breach, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if !isUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := checkElements(ctx, tx, "id", "element", []string{id}, "incident"); err != nil {
		return nil, engine.ErrNotFound
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if err := checkLen("reason", in.Reason, 2000); err != nil {
		return nil, err
	}
	var at *time.Time
	switch {
	case in.Clear:
	case in.NotRequired:
		if in.Reason == "" {
			return nil, engine.InvalidCode("validation.privacy.reason_required", "reason", "indica perché la notifica non è dovuta")
		}
	default:
		t := s.now()
		if strings.TrimSpace(in.NotifiedAt) != "" {
			p, err := time.Parse(time.RFC3339, strings.TrimSpace(in.NotifiedAt))
			if err != nil {
				return nil, engine.DateInvalid("notified_at", "data e ora non valide (formato RFC 3339)")
			}
			t = p
		}
		if t.After(s.now().Add(5 * time.Minute)) {
			return nil, engine.InvalidCode("validation.privacy.notified_future", "notified_at", "la notifica non può essere nel futuro")
		}
		at = &t
	}
	reason := in.Reason
	if !in.NotRequired {
		reason = ""
	}
	if err := privacysql.New(tx).NotifyIncident(ctx, privacysql.NotifyIncidentParams{IncidentID: id, NotifiedAt: at,
		MemberID: sqlval.OptionalString(actor.MemberID), NotRequired: in.NotRequired && !in.Clear, Reason: reason}); err != nil {
		return nil, err
	}
	if err := auditEv(ctx, tx, actor, "privacy.breach.notify", "incident", id, breachNotifyAudit{NotRequired: in.NotRequired && !in.Clear, Cleared: in.Clear}); err != nil {
		return nil, err
	}
	return s.Breach(ctx, tx, actor, id)
}

// ---------------------------------------------------------------------------
// La violazione vista da chi gestisce l'incidente

// EventBreachPossible: evento della notifica al DPO per un incidente che tocca dati personali.
const EventBreachPossible = "privacy_breach_possible"

// EventBreachToAssess: evento della notifica al DPO per un incidente da valutare (nessuna scadenza).
const EventBreachToAssess = "privacy_breach_to_assess"

// IncidentNotice è la fascia «Possibile violazione di dati personali» della scheda dell'incidente:
// la vede chi vede l'incidente, senza i permessi della privacy (i trattamenti non si mostrano).
type IncidentNotice struct {
	// Source: manual (segnato dal DPO), treatment, application.
	Source string `json:"source"`
	// Applications: le applicazioni colpite che dichiarano dati personali.
	Applications []string   `json:"applications"`
	DeadlineAt   time.Time  `json:"deadline_at"`
	HoursLeft    float64    `json:"hours_left"`
	Status       string     `json:"status"` // open, overdue, notified, notified_late, not_required, to_assess
	NotifiedAt   *time.Time `json:"notified_at"`
	// DPOs: chi ha il ruolo con privacy.write e riceve l'avviso; AlertedAt: quando è partito.
	DPOs      []string   `json:"dpos"`
	AlertedAt *time.Time `json:"alerted_at"`
}

// IncidentPrivacy restituisce la fascia della violazione per un incidente, nil se non tocca dati
// personali (o se il DPO l'ha escluso). Per un incidente ancora da valutare lo stato è to_assess. Nessun controllo di permesso: lo fa chi mostra l'incidente.
func IncidentPrivacy(ctx context.Context, tx pgx.Tx, incidentID string) (*IncidentNotice, error) {
	list, err := New().breaches(ctx, tx, false, incidentID)
	if err != nil || len(list) == 0 || (!list[0].Personal && !list[0].ToAssess) {
		return nil, err
	}
	b := list[0]
	n := &IncidentNotice{Source: b.Source, Applications: []string{}, DeadlineAt: b.DeadlineAt, HoursLeft: b.HoursLeft, Status: b.Status, NotifiedAt: b.NotifiedAt}
	for _, a := range b.Application {
		if a.Personal {
			n.Applications = append(n.Applications, a.Name)
		}
	}
	_, names, err := dpos(ctx, tx)
	if err != nil {
		return nil, err
	}
	n.DPOs = names
	n.AlertedAt, err = privacysql.New(tx).FirstBreachAlert(ctx, privacysql.FirstBreachAlertParams{ElementID: &incidentID, Kind: notify.KindRisk,
		EventPossible: EventBreachPossible, EventToAssess: EventBreachToAssess})
	if err != nil {
		return nil, err
	}
	return n, nil
}

// dpos: i membri attivi con un ruolo d'organizzazione che dà privacy.write (non chi ha tutto per
// amministrazione: l'avviso va a chi tiene la privacy).
func dpos(ctx context.Context, tx pgx.Tx) (ids, names []string, err error) {
	return membersWith(ctx, tx, rbac.PrivacyWrite)
}

// IncidentManagers: chi apre e gestisce gli incidenti (un ruolo d'organizzazione con
// incident.manage). La Vista DPO lo nomina a chi non può aprire un incidente da sé:
// una violazione dei dati si registra su un incidente.
func IncidentManagers(ctx context.Context, tx pgx.Tx) ([]string, error) {
	_, names, err := membersWith(ctx, tx, rbac.IncidentManage)
	return names, err
}

// membersWith: i membri attivi con un ruolo d'organizzazione che dà il permesso (non chi ha tutto
// per amministrazione).
func membersWith(ctx context.Context, tx pgx.Tx, perm string) (ids, names []string, err error) {
	rows, err := privacysql.New(tx).MembersWithPermission(ctx, perm)
	if err != nil {
		return nil, nil, err
	}
	names = []string{}
	for _, r := range rows {
		ids, names = append(ids, r.ID), append(names, r.DisplayName)
	}
	return ids, names, nil
}

// AlertDPO avvisa il DPO, una volta sola, quando un incidente risulta toccare dati personali e la
// notifica al Garante non è ancora registrata. La chiama il modulo degli incidenti dopo la
// creazione e dopo ogni collegamento di un'applicazione.
func AlertDPO(ctx context.Context, tx pgx.Tx, actor engine.Actor, incidentID string) error {
	n, err := IncidentPrivacy(ctx, tx, incidentID)
	if err != nil || n == nil || n.AlertedAt != nil || (n.Status != "open" && n.Status != "overdue" && n.Status != "to_assess") {
		return err
	}
	ids, _, err := dpos(ctx, tx)
	if err != nil || len(ids) == 0 {
		return err
	}
	notice := notify.Notice{Kind: notify.KindRisk, ElementID: incidentID, ActorID: actor.MemberID, Members: ids}
	if n.Status == "to_assess" {
		_, err = notify.EmitPayload(ctx, tx, notice, breachAlertPayload{Event: EventBreachToAssess})
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notice, breachAlertPayload{Event: EventBreachPossible, Due: n.DeadlineAt.In(rome()).Format("02/01/2006 15:04")})
	return err
}

// breachAlertPayload è il contenuto dell'avviso al DPO; «due» manca quando l'incidente è solo da valutare.
type breachAlertPayload struct {
	Event string `json:"event"`
	Due   string `json:"due,omitempty"`
}

// breachMarkAudit e breachNotifyAudit sono i dati registrati nel registro degli eventi.
type breachMarkAudit struct {
	Personal   bool `json:"personal"`
	Treatments int  `json:"treatments"`
}

type breachNotifyAudit struct {
	NotRequired bool `json:"not_required"`
	Cleared     bool `json:"cleared"`
}

// rome: il fuso delle scadenze nelle notifiche, come per le notifiche normative degli incidenti.
func rome() *time.Location {
	if l, err := time.LoadLocation("Europe/Rome"); err == nil {
		return l
	}
	return time.UTC
}

func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.risk." + EventBreachPossible: {
			It: "Possibile violazione di dati personali: incidente {key}, notifica al Garante entro {due}",
			En: "Possible personal data breach: incident {key}, notify the supervisory authority by {due}"},
		"notify.risk." + EventBreachToAssess: {
			It: "Incidente {key} su dati personali: da valutare se è una violazione",
			En: "Incident {key} involves personal data: assess whether it is a breach"},
	})
}
