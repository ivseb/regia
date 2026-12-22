package report

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Sections sono i testi del report (markdown).
type Sections struct {
	Summary   string            `json:"summary"`   // sintesi
	Done      string            `json:"done"`      // attività fatte nel periodo
	Next      string            `json:"next"`      // prossime attività
	Risks     string            `json:"risks"`     // rischi e problemi
	Decisions string            `json:"decisions"` // richieste di decisione
	Notes     map[string]string `json:"notes"`     // nota per semaforo: schedule, cost, scope, risk
}

// Report è uno status report.
type Report struct {
	ID             string     `json:"id"`
	ElementID      string     `json:"element_id"`
	ElementKey     string     `json:"element_key"`
	ElementTitle   string     `json:"element_title"`
	PeriodStart    *string    `json:"period_start"`
	PeriodEnd      string     `json:"period_end"`
	Status         string     `json:"status"` // draft | submitted
	Overall        string     `json:"overall"`
	Schedule       string     `json:"schedule"`
	Cost           string     `json:"cost"`
	Scope          string     `json:"scope"`
	Risk           string     `json:"risk"`
	Sections       Sections   `json:"sections"`
	Data           Snapshot   `json:"data"`
	AuthorID       *string    `json:"author_id"`
	Author         *string    `json:"author"`
	SubmittedAt    *time.Time `json:"submitted_at"`
	AcknowledgedBy *string    `json:"acknowledged_by"`
	Acknowledger   *string    `json:"acknowledged_by_name"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	Version        int        `json:"version"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	// PrevID è il report inviato precedente (per il confronto).
	PrevID         *string `json:"prev_id"`
	CanEdit        bool    `json:"can_edit"`
	CanAcknowledge bool    `json:"can_acknowledge"`
}

// request: la richiesta (o il progetto) letta dall'attore. Gli status report
// sono interni: servono i permessi di lettura del tenant (il richiedente del portale non li vede).
func (s *Service) request(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrNotFound
	}
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != RequestType && (el.TypeKey != ProjectType || s.ProjectSnapshot == nil) {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// editorRoles scrivono i report della richiesta (oltre a chi ha element.write).
var editorRoles = []string{"project_manager", "demand_manager", "pmo"}

func (s *Service) canEdit(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (bool, error) {
	if ok, err := engine.WritesElement(ctx, tx, actor, elementID); err != nil || ok {
		return ok, err
	}
	return engine.HasRole(ctx, tx, elementID, actor.MemberID, editorRoles)
}

// canAcknowledge: sponsor e PMO della richiesta, o il governo del portafoglio, prendono visione.
func (s *Service) canAcknowledge(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (bool, error) {
	if actor.Has(rbac.PortfolioAdmin) {
		return true, nil
	}
	return engine.HasRole(ctx, tx, elementID, actor.MemberID, []string{"sponsor", "pmo"})
}

// Schedule è la periodicità della richiesta con la prossima scadenza.
type Schedule struct {
	Frequency        *string  `json:"frequency"` // null = quella del tenant
	EffectiveFreq    string   `json:"effective_frequency"`
	NextDue          *string  `json:"next_due"`
	Overdue          bool     `json:"overdue"`
	Expected         bool     `json:"expected"` // la richiesta è in una fase in cui il report è atteso
	LastOverall      *string  `json:"last_overall"`
	LastPeriodEnd    *string  `json:"last_period_end"`
	TenantFrequency  string   `json:"tenant_frequency"`
	ReminderDays     int      `json:"reminder_days"`
	ExpectedInPhases []string `json:"expected_in_phases"`
}

func (s *Service) schedule(ctx context.Context, tx pgx.Tx, el *engine.Element, st Settings, today time.Time) (Schedule, error) {
	sc := Schedule{TenantFrequency: st.Frequency, EffectiveFreq: st.Frequency, ReminderDays: st.ReminderDays, ExpectedInPhases: st.Phases}
	row, err := reportsql.New(tx).ReportSchedule(ctx, el.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return sc, err
	}
	next := row.NextDue
	sc.Frequency, sc.LastOverall = row.Frequency, row.LastOverall
	if sc.Frequency != nil {
		sc.EffectiveFreq = *sc.Frequency
	}
	sc.NextDue, sc.LastPeriodEnd = DayPtr(next), DayPtr(row.LastPeriodEnd)
	for _, p := range st.Phases {
		if p == el.State {
			sc.Expected = el.ResolvedAt == nil
		}
	}
	// Il progetto: il report è atteso mentre è in corso.
	if el.TypeKey == ProjectType {
		sc.Expected = el.ResolvedAt == nil && el.StateCategory == "in_progress"
	}
	sc.Overdue = sc.Expected && next != nil && next.Before(today)
	return sc, nil
}

// List è lo storico dei report della richiesta (dal più recente) con la periodicità.
type List struct {
	Items    []*Report `json:"items"`
	Schedule Schedule  `json:"schedule"`
	CanEdit  bool      `json:"can_edit"`
	// Project: la richiesta è confluita in un progetto (progetti): gli status report ora
	// sono lì; quelli della richiesta restano consultabili.
	Project *ProjectLink `json:"project,omitempty"`
	// Managers: i PM (o i demand manager) a cui va «Chiedi un aggiornamento»; CanAskUpdate: chi guarda
	// può chiederlo (ask_update.go).
	Managers     []string `json:"managers"`
	CanAskUpdate bool     `json:"can_ask_update"`
}

// ProjectLink è il progetto in cui la richiesta è confluita, con l'ultimo report inviato.
type ProjectLink struct {
	ID    string `json:"id,omitempty"`
	Key   string `json:"key,omitempty"`
	Title string `json:"title,omitempty"`
	// Restricted: l'attore non legge il progetto (niente chiave, titolo né report).
	Restricted bool    `json:"restricted,omitempty"`
	Latest     *Report `json:"latest"`
	Submitted  int     `json:"submitted"`
}

// projectOf restituisce il progetto in cui è confluita la richiesta ("" se non c'è).
func projectOf(ctx context.Context, tx pgx.Tx, requestID string) (string, error) {
	id, err := reportsql.New(tx).ProjectOfRequest(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// projectLink: il riepilogo del progetto della richiesta, con i limiti di chi legge.
func (s *Service) projectLink(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (*ProjectLink, error) {
	ok, err := s.Eng.CanRead(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &ProjectLink{Restricted: true}, nil
	}
	l := &ProjectLink{ID: projectID}
	sum, err := reportsql.New(tx).ProjectSummary(ctx, projectID)
	if err != nil {
		return nil, err
	}
	l.Key, l.Title, l.Submitted = sqlval.Deref(sum.Ref), sum.Title, int(sum.Submitted)
	r, err := LatestSubmittedReport(ctx, tx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.redactProject(ctx, tx, actor, r); err != nil {
		return nil, err
	}
	l.Latest = r
	return l, nil
}

// List dà gli status report di una richiesta con la periodicità e le azioni consentite. Le bozze le vede solo
// chi può scrivere il report.
func (s *Service) List(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*List, error) {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out := &List{Items: []*Report{}}
	if out.CanEdit, err = s.canEdit(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	if out.Items, err = s.listItems(ctx, tx, el.ID, out.CanEdit); err != nil {
		return nil, err
	}
	if err := s.markListPermissions(ctx, tx, actor, el.ID, out); err != nil {
		return nil, err
	}
	if err := s.fillListSchedule(ctx, tx, actor, el, out); err != nil {
		return nil, err
	}
	return out, nil
}

// listItems legge i report della richiesta; le bozze le vede solo chi può scriverle.
func (s *Service) listItems(ctx context.Context, tx pgx.Tx, elementID string, canEdit bool) ([]*Report, error) {
	rows, err := reportsql.New(tx).ListReports(ctx, reportsql.ListReportsParams{ElementID: elementID, IncludeDrafts: canEdit})
	if err != nil {
		return nil, err
	}
	items := []*Report{}
	for _, row := range rows {
		r, err := ReportFromRow(ReportRow(row))
		if err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, nil
}

// markListPermissions imposta su ogni report chi può modificarlo o prenderlo in carico e oscura i dati del progetto.
func (s *Service) markListPermissions(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string, out *List) error {
	ack, err := s.canAcknowledge(ctx, tx, actor, elementID)
	if err != nil {
		return err
	}
	for _, r := range out.Items {
		r.CanEdit = out.CanEdit && r.Status == "draft"
		r.CanAcknowledge = ack && r.Status == "submitted" && r.AcknowledgedAt == nil && (r.AuthorID == nil || *r.AuthorID != actor.MemberID || engine.ActsAsAdmin(actor))
		if err := s.redactProject(ctx, tx, actor, r); err != nil {
			return err
		}
	}
	return nil
}

// fillListSchedule aggiunge la scadenza del prossimo report, chi può chiederne uno e il progetto che lo richiede.
func (s *Service) fillListSchedule(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *List) error {
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return err
	}
	out.Schedule, err = s.schedule(ctx, tx, el, st, c.Today)
	if err != nil {
		return err
	}
	if out.CanAskUpdate, out.Managers, err = s.canAskUpdate(ctx, tx, actor, el.ID); err != nil {
		return err
	}
	if out.Managers == nil {
		out.Managers = []string{}
	}
	if el.TypeKey == RequestType {
		pid, err := projectOf(ctx, tx, el.ID)
		if err != nil {
			return err
		}
		if pid != "" {
			if out.Project, err = s.projectLink(ctx, tx, actor, pid); err != nil {
				return err
			}
			// Il report ora lo chiede il progetto.
			out.Schedule.Expected, out.Schedule.Overdue = false, false
		}
	}
	return nil
}

// Get legge un report (le bozze solo per chi può scriverle).
func (s *Service) Get(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Report, error) {
	if !UuidOK(id) {
		return nil, engine.ErrNotFound
	}
	row, err := reportsql.New(tx).ReportByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r, err := ReportFromRow(row)
	if err != nil {
		return nil, err
	}
	if _, err := s.request(ctx, tx, actor, r.ElementID); err != nil {
		return nil, err
	}
	edit, err := s.canEdit(ctx, tx, actor, r.ElementID)
	if err != nil {
		return nil, err
	}
	if r.Status == "draft" && !edit {
		return nil, engine.ErrNotFound
	}
	r.CanEdit = edit && r.Status == "draft"
	ack, err := s.canAcknowledge(ctx, tx, actor, r.ElementID)
	if err != nil {
		return nil, err
	}
	r.CanAcknowledge = ack && r.Status == "submitted" && r.AcknowledgedAt == nil && (r.AuthorID == nil || *r.AuthorID != actor.MemberID || engine.ActsAsAdmin(actor))
	return r, s.redactProject(ctx, tx, actor, r)
}

func UuidOK(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdef", c) {
				return false
			}
		}
	}
	return true
}

// Prefill è la bozza proposta dai dati, senza salvarla.
type Prefill struct {
	PeriodStart string   `json:"period_start"`
	PeriodEnd   string   `json:"period_end"`
	Sections    Sections `json:"sections"`
	Data        Snapshot `json:"data"`
}

// period: il periodo del nuovo report, dal giorno dopo l'ultimo inviato.
func (s *Service) period(ctx context.Context, tx pgx.Tx, el *engine.Element, end time.Time, freq string) (time.Time, error) {
	last, err := reportsql.New(tx).LastSubmittedPeriodEnd(ctx, reportsql.LastSubmittedPeriodEndParams{ElementID: el.ID, Before: end})
	if err != nil {
		return time.Time{}, err
	}
	if last != nil {
		return last.AddDate(0, 0, 1), nil
	}
	switch freq {
	case "weekly":
		return end.AddDate(0, 0, -6), nil
	case "monthly":
		return end.AddDate(0, -1, 1), nil
	default:
		return end.AddDate(0, 0, -13), nil
	}
}

func (s *Service) prefill(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, endS string) (*Prefill, error) {
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	end := c.Today
	if endS != "" {
		if end, err = ParseDay("period_end", endS); err != nil {
			return nil, err
		}
	} else {
		// Se oggi c'è già un report, il nuovo chiude il giorno dopo l'ultimo.
		last, err := reportsql.New(tx).LastPeriodEnd(ctx, el.ID)
		if err != nil {
			return nil, err
		}
		if last != nil && !last.Before(end) {
			end = last.AddDate(0, 0, 1)
		}
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	sc, err := s.schedule(ctx, tx, el, st, c.Today)
	if err != nil {
		return nil, err
	}
	start, err := s.period(ctx, tx, el, end, sc.EffectiveFreq)
	if err != nil {
		return nil, err
	}
	sn, err := s.snapshot(ctx, tx, actor, el, end)
	if err != nil {
		return nil, err
	}
	sec, err := s.prefillText(ctx, tx, el, sn, start, end, sc.EffectiveFreq)
	if err != nil {
		return nil, err
	}
	sec.Notes = map[string]string{}
	for dim, why := range sn.Suggested.Reasons {
		sec.Notes[dim] = strings.Join(why, "; ")
	}
	return &Prefill{PeriodStart: Day(start), PeriodEnd: Day(end), Sections: sec, Data: *sn}, nil
}

// Preview restituisce la precompilazione senza salvare.
func (s *Service) Preview(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, end string) (*Prefill, error) {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canEdit(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	} else if !ok && el.TypeKey == ProjectType {
		return nil, engine.ErrForbidden // la precompilazione porta i numeri dell'autore
	}
	return s.prefill(ctx, tx, actor, el, end)
}

// Create apre la bozza del report del periodo, precompilata dai dati.
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, end string) (*Report, error) {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canEdit(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	// La richiesta confluita in un progetto non ha report nuovi: li scrive il progetto.
	if el.TypeKey == RequestType {
		if pid, err := projectOf(ctx, tx, el.ID); err != nil {
			return nil, err
		} else if pid != "" {
			return nil, engine.InvalidCode("validation.report.status_in_project", "element", "la richiesta è confluita in un progetto: lo status report si scrive sul progetto")
		}
	}
	q := reportsql.New(tx)
	drafts, err := q.CountDraftReports(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if drafts > 0 {
		return nil, engine.Duplicate("status", "c'è già una bozza: completala o eliminala")
	}
	p, err := s.prefill(ctx, tx, actor, el, end)
	if err != nil {
		return nil, err
	}
	periodEnd, err := ParseDay("period_end", p.PeriodEnd)
	if err != nil {
		return nil, err
	}
	dup, err := q.ReportPeriodTaken(ctx, reportsql.ReportPeriodTakenParams{ElementID: el.ID, PeriodEnd: periodEnd})
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.Duplicate("period_end", "esiste già un report con fine periodo %s", p.PeriodEnd)
	}
	id := db.NewID()
	sum, _ := json.Marshal(p.Sections)
	data, _ := json.Marshal(p.Data)
	g := p.Data.Suggested
	periodStart, err := ParseOptionalDay(&p.PeriodStart)
	if err != nil {
		return nil, err
	}
	if err := q.CreateReport(ctx, reportsql.CreateReportParams{ID: id, ElementID: el.ID, PeriodStart: periodStart, PeriodEnd: periodEnd,
		Overall: g.Overall, Schedule: &g.Schedule, Cost: &g.Cost, Scope: &g.Scope, Risk: &g.Risk, Summary: sum, Data: data,
		AuthorID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "status_report.create", EntityType: "status_report", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		ReportAudit{Element: el.ID, PeriodEnd: &p.PeriodEnd}); err != nil {
		return nil, err
	}
	return s.Get(ctx, tx, actor, id)
}
