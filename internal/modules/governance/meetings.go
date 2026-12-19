package governance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Stati della seduta.
const (
	Planned   = "planned"   // pianificata
	Convened  = "convened"  // convocata
	Held      = "held"      // svolta
	Minuted   = "minuted"   // verbalizzata
	Cancelled = "cancelled" // annullata
)

// StatusNames sono le etichette italiane degli stati.
var StatusNames = map[string]string{Planned: "pianificata", Convened: "convocata", Held: "svolta", Minuted: "verbalizzata", Cancelled: "annullata"}

// Outcomes sono le decisioni ammesse su un punto dell'ordine del giorno.
var Outcomes = map[string]string{
	"approved":                 "approvata",
	"approved_with_conditions": "approvata con condizioni",
	"rejected":                 "respinta",
	"deferred":                 "rinviata",
	"informational":            "presa d'atto",
}

// Summary è una seduta nel calendario.
type Summary struct {
	ID          string    `json:"id"`
	BodyID      string    `json:"body_id"`
	Body        string    `json:"body"`
	BodyKind    string    `json:"body_kind"`
	Title       string    `json:"title"`
	ScheduledAt time.Time `json:"scheduled_at"`
	Location    string    `json:"location"`
	Link        string    `json:"link"`
	Status      string    `json:"status"`
	Items       int       `json:"items"`
	Decided     int       `json:"decided"`
}

// Meetings elenca le sedute tra from e to (estremi facoltativi), eventualmente di un organo.
func (s *Service) Meetings(ctx context.Context, tx pgx.Tx, actor engine.Actor, from, to *time.Time, bodyID string) ([]Summary, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := tx.Query(ctx, `
		select m.id, b.id, b.name, b.kind, m.title, m.scheduled_at, m.location, m.link, m.status,
		       (select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id),
		       (select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id and i.outcome is not null)
		from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
		where ($1::timestamptz is null or m.scheduled_at >= $1) and ($2::timestamptz is null or m.scheduled_at < $2)
		  and ($3 = '' or m.body_id::text = $3)
		order by m.scheduled_at, m.id limit 500`, from, to, bodyID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Summary])
	if out == nil {
		out = []Summary{}
	}
	return out, err
}

// Item è un punto dell'ordine del giorno.
type Item struct {
	Ordinal       int        `json:"ordinal"`
	ElementID     string     `json:"element_id"`
	Key           string     `json:"key"`
	Title         string     `json:"title"`
	State         string     `json:"state"`
	StateCategory string     `json:"state_category"`
	IsMandatory   bool       `json:"is_mandatory"`
	AmountCents   *int64     `json:"amount_cents"`
	Score         *float64   `json:"score"`
	Proposed      bool       `json:"proposed"`    // proposto dal sistema
	StepActive    bool       `json:"step_active"` // c'è un passo di approvazione attivo dell'organo
	Outcome       *string    `json:"outcome"`
	Note          *string    `json:"note"`
	Conditions    *string    `json:"conditions"`
	DecidedBy     *string    `json:"decided_by"`
	DecidedAt     *time.Time `json:"decided_at"`
	// Purpose: a che titolo il punto è all'ordine del giorno (decisione, revisione a posteriori, campione,
	// informazione, revoca); TypeKey e TypeName dicono che cosa è l'elemento.
	Purpose     string `json:"purpose"`
	PurposeName string `json:"purpose_name" db:"-"`
	TypeKey     string `json:"type"`
	TypeName    string `json:"type_name"`
	// Ask e Summary: che cosa si chiede di decidere (dalla proposta) e la descrizione breve della richiesta.
	Ask     string `json:"ask"`
	Summary string `json:"summary"`
	// Corrections: correzioni prima del verbale e rettifiche dopo, dalla più vecchia (corrections.go).
	Corrections []Correction `json:"corrections" db:"-"`
	// PriorDecisions, Budget, Conflicts: il contesto per chi decide (context.go).
	PriorDecisions []PriorDecision `json:"prior_decisions" db:"-"`
	Budget         *ItemBudget     `json:"budget,omitempty" db:"-"`
	Conflicts      []Conflict      `json:"conflicts" db:"-"`
	// OpenApproval: senza un passo attivo dell'organo, l'approvazione in corso sulla richiesta e chi
	// la decide (open_steps.go): la decisione della seduta non sposta la richiesta.
	OpenApproval *OpenApproval `json:"open_approval,omitempty" db:"-"`
}

// Proposal è una richiesta che attende una decisione dell'organo e non è ancora in calendario.
type Proposal struct {
	ElementID   string    `json:"element_id"`
	Key         string    `json:"key"`
	Title       string    `json:"title"`
	State       string    `json:"state"`
	IsMandatory bool      `json:"is_mandatory"`
	AmountCents *int64    `json:"amount_cents"`
	Score       *float64  `json:"score"`
	RequestedAt time.Time `json:"requested_at"`
	// Qualunque elemento con un passo dell'organo può essere proposto: il tipo e i suoi campi compilati.
	TypeKey  string          `json:"type"`
	TypeName string          `json:"type_name"`
	Fields   []ProposalField `json:"fields" db:"-"`
}

// ProposalField è un campo compilato dell'elemento proposto, già leggibile.
type ProposalField struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Attendee è un membro dell'organo alla seduta.
type Attendee struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	Voting   bool   `json:"voting"`
	Present  bool   `json:"present"`
}

// Quorum: votanti presenti rispetto al richiesto.
type Quorum struct {
	Required int  `json:"required"`
	Present  int  `json:"present"`
	Voting   int  `json:"voting"`
	Reached  bool `json:"reached"`
	// Unreachable: i votanti attivi sono meno del quorum richiesto, quindi la seduta non può deliberare
	// finché non cambia la composizione dell'organo o il quorum.
	Unreachable bool `json:"unreachable"`
}

// Meeting è il dettaglio della seduta.
type Meeting struct {
	ID                string     `json:"id"`
	BodyID            string     `json:"body_id"`
	Body              string     `json:"body"`
	BodyKind          string     `json:"body_kind"`
	Title             string     `json:"title"`
	ScheduledAt       time.Time  `json:"scheduled_at"`
	Location          string     `json:"location"`
	Link              string     `json:"link"`
	Status            string     `json:"status"`
	ConvenedAt        *time.Time `json:"convened_at"`
	HeldAt            *time.Time `json:"held_at"`
	ChairID           *string    `json:"chair_id"`
	Chair             *string    `json:"chair"`
	SecretaryID       *string    `json:"secretary_id"`
	Secretary         *string    `json:"secretary"`
	Items             []Item     `json:"items"`
	Proposals         []Proposal `json:"proposals"`
	Attendance        []Attendee `json:"attendance"`
	Quorum            Quorum     `json:"quorum"`
	Minutes           *string    `json:"minutes"`       // testo salvato (bozza o verbale approvato)
	MinutesDraft      string     `json:"minutes_draft"` // bozza generata dalle decisioni
	MinutesApprovedAt *time.Time `json:"minutes_approved_at"`
	MinutesApprovedBy *string    `json:"minutes_approved_by"`
	MinutesHash       *string    `json:"minutes_hash"`
	// Notified: quante persone sono state avvisate dall'ultimo punto aggiunto (solo a seduta convocata).
	Notified   int  `json:"notified,omitempty"`
	CanManage  bool `json:"can_manage"`  // presidente, segretario o governo del portafoglio
	CanDecide  bool `json:"can_decide"`  // presidente o segretario
	CanApprove bool `json:"can_approve"` // presidente: approva il verbale
	// CanCorrect: chi guarda può correggere una decisione: presidente o segretario a seduta
	// svolta, il solo presidente con una rettifica dopo il verbale.
	CanCorrect bool `json:"can_correct"`
	// ByAdmin: chi guarda non presiede né verbalizza ma amministra l'organizzazione: decide, scrive e approva
	// il verbale d'ufficio, al posto di Officers, con la motivazione (engine/by_admin.go).
	ByAdmin  bool   `json:"by_admin,omitempty"`
	Officers string `json:"officers,omitempty"`
	// Annullamento: perché, chi e quando.
	CancelReason  *string    `json:"cancel_reason"`
	CancelledAt   *time.Time `json:"cancelled_at"`
	CancelledBy   *string    `json:"cancelled_by"`
	quorumSetting *int
	localTime     time.Time
	actor         engine.Actor
}

// head legge la seduta con l'organo e i ruoli dell'attore.
func (s *Service) head(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, lock bool) (*Meeting, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	q := `select m.id, b.id, b.name, b.kind, m.title, m.scheduled_at, m.location, m.link, m.status, m.convened_at, m.held_at,
		       b.chair_id, c.display_name, b.secretary_id, sec.display_name, m.minutes_text, m.minutes_approved_at, ma.display_name,
		       m.minutes_hash, b.quorum, (m.scheduled_at at time zone coalesce((select t.default_timezone from tenants t where t.id = m.tenant_id), 'Europe/Rome')),
		       m.cancel_reason, m.cancelled_at, cb.display_name
		from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
		left join members c on c.tenant_id = b.tenant_id and c.id = b.chair_id
		left join members sec on sec.tenant_id = b.tenant_id and sec.id = b.secretary_id
		left join members ma on ma.tenant_id = m.tenant_id and ma.id = m.minutes_approved_by
		left join members cb on cb.tenant_id = m.tenant_id and cb.id = m.cancelled_by
		where m.id = $1`
	if lock {
		q += " for update of m"
	}
	m := &Meeting{actor: actor}
	err := tx.QueryRow(ctx, q, id).Scan(&m.ID, &m.BodyID, &m.Body, &m.BodyKind, &m.Title, &m.ScheduledAt, &m.Location, &m.Link, &m.Status,
		&m.ConvenedAt, &m.HeldAt, &m.ChairID, &m.Chair, &m.SecretaryID, &m.Secretary, &m.Minutes, &m.MinutesApprovedAt, &m.MinutesApprovedBy,
		&m.MinutesHash, &m.quorumSetting, &m.localTime, &m.CancelReason, &m.CancelledAt, &m.CancelledBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	officer := (m.ChairID != nil && *m.ChairID == actor.MemberID) || (m.SecretaryID != nil && *m.SecretaryID == actor.MemberID)
	chair := m.ChairID != nil && *m.ChairID == actor.MemberID
	admin := engine.ActsAsAdmin(actor)
	m.CanDecide = officer || admin
	m.CanManage = officer || actor.Has(rbac.PortfolioAdmin)
	m.CanApprove = chair || admin
	m.CanCorrect = (m.Status == Held && m.CanDecide) || (m.Status == Minuted && m.CanApprove)
	m.ByAdmin = admin && !officer
	var who []string
	if m.Chair != nil {
		who = append(who, "presidente "+*m.Chair)
	}
	if m.Secretary != nil {
		who = append(who, "segretario "+*m.Secretary)
	}
	m.Officers = strings.Join(who, ", ")
	if m.Officers == "" {
		m.Officers = "chi presiede l'organo"
	}
	return m, nil
}

// Meeting restituisce il dettaglio: ordine del giorno, proposte, presenze, quorum, verbale.
func (s *Service) Meeting(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, false)
	if err != nil {
		return nil, err
	}
	if err := s.fill(ctx, tx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Service) fill(ctx context.Context, tx pgx.Tx, m *Meeting) error {
	rows, err := tx.Query(ctx, `
		select i.ordinal, e.id, coalesce(e.ref, ''), e.title, coalesce(o.name, ''), coalesce(o.category, ''),
		       coalesce(d.is_mandatory, false), coalesce(
		         (select rq.amount_cents from approval_requests rq where rq.tenant_id = e.tenant_id and rq.element_id = e.id
		            order by rq.requested_at desc limit 1), d.estimate_high_cents),
		       d.score, i.proposed,
		       exists (select 1 from approval_step_assignees a
		         join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id and st.decision = 'pending'
		         join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
		         where a.tenant_id = e.tenant_id and a.body_id = $2 and rq.element_id = e.id),
		       i.outcome, i.note, i.conditions, dm.display_name, i.decided_at, i.purpose, t.key, t.name,
		       coalesce(i.ask, ''), left(coalesce(e.body_text, ''), 300)
		from meeting_items i
		join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = i.tenant_id and e.id = i.element_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join ext_demand d on d.tenant_id = e.tenant_id and d.element_id = e.id
		left join members dm on dm.tenant_id = i.tenant_id and dm.id = i.decided_by
		where i.meeting_id = $1 order by i.ordinal, e.number`, m.ID, m.BodyID)
	if err != nil {
		return err
	}
	if m.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Item]); err != nil {
		return err
	}
	if m.Items == nil {
		m.Items = []Item{}
	}
	for i := range m.Items {
		m.Items[i].PurposeName = Purposes[m.Items[i].Purpose]
	}
	if err := fillCorrections(ctx, tx, m); err != nil {
		return err
	}
	if err := fillOpenApprovals(ctx, tx, m); err != nil {
		return err
	}
	m.Proposals = []Proposal{}
	if m.Status != Minuted && m.Status != Cancelled {
		if m.Proposals, err = proposals(ctx, tx, m.BodyID, m.ID); err != nil {
			return err
		}
		if err := s.describeProposals(ctx, tx, m.actor, m.Proposals); err != nil {
			return err
		}
	}
	// Chi è sospeso non fa numero: non vota, anche se era tra i convocati.
	rows, err = tx.Query(ctx, `select a.member_id, mb.display_name, a.voting and mb.status = 'active', a.present from meeting_attendance a
		join members mb on mb.tenant_id = a.tenant_id and mb.id = a.member_id
		where a.meeting_id = $1 order by mb.display_name`, m.ID)
	if err != nil {
		return err
	}
	if m.Attendance, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Attendee]); err != nil {
		return err
	}
	if m.Attendance == nil {
		m.Attendance = []Attendee{}
	}
	for _, a := range m.Attendance {
		if a.Voting {
			m.Quorum.Voting++
			if a.Present {
				m.Quorum.Present++
			}
		}
	}
	m.Quorum.Required = quorumRequired(m.quorumSetting, m.Quorum.Voting)
	m.Quorum.Reached = m.Quorum.Voting > 0 && m.Quorum.Present >= m.Quorum.Required
	m.Quorum.Unreachable = m.Quorum.Voting < m.Quorum.Required
	if err := s.fillContext(ctx, tx, m); err != nil {
		return err
	}
	m.MinutesDraft = draftMinutes(m)
	return nil
}

// proposals: richieste con un passo di approvazione attivo assegnato all'organo, non
// ancora all'ordine del giorno di questa seduta né in attesa in un'altra seduta aperta.
func proposals(ctx context.Context, tx pgx.Tx, bodyID, meetingID string) ([]Proposal, error) {
	rows, err := tx.Query(ctx, `
		select e.id, coalesce(e.ref, ''), e.title, coalesce(o.name, ''), coalesce(d.is_mandatory, false),
		       rq.amount_cents, d.score, rq.requested_at, t.key, t.name
		from approval_step_assignees a
		join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id and st.decision = 'pending'
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
		join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join ext_demand d on d.tenant_id = e.tenant_id and d.element_id = e.id
		where a.body_id = $1
		  and not exists (select 1 from meeting_items i where i.tenant_id = e.tenant_id and i.meeting_id = $2 and i.element_id = e.id)
		  and not exists (select 1 from meeting_items i join meetings om on om.tenant_id = i.tenant_id and om.id = i.meeting_id
		                  where i.tenant_id = e.tenant_id and i.element_id = e.id and i.outcome is null and om.id <> $2
		                    and om.status in ('planned','convened','held'))
		order by coalesce(d.is_mandatory, false) desc, d.score desc nulls last, rq.requested_at`, bodyID, meetingID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Proposal])
	if out == nil {
		out = []Proposal{}
	}
	return out, err
}

// describeProposals aggiunge a ogni proposta i campi compilati del suo tipo (al massimo sei): la proposta
// non è più solo una richiesta, e chi decide vuole vedere di che cosa si tratta.
func (s *Service) describeProposals(ctx context.Context, tx pgx.Tx, actor engine.Actor, ps []Proposal) error {
	for i := range ps {
		ps[i].Fields = []ProposalField{}
		if ps[i].TypeKey == "business_request" {
			continue
		}
		el, err := s.eng.Get(ctx, tx, actor, ps[i].ElementID)
		if err != nil {
			if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
				continue
			}
			return err
		}
		views, err := s.eng.FieldViews(ctx, tx, el)
		if err != nil {
			return err
		}
		for _, v := range views {
			if len(ps[i].Fields) >= 6 {
				break
			}
			if txt := fieldText(v); txt != "" {
				ps[i].Fields = append(ps[i].Fields, ProposalField{Key: v.Key, Name: v.Name, Value: txt})
			}
		}
	}
	return nil
}

// fieldText è il valore di un campo come testo breve; vuoto se non è compilato.
func fieldText(v engine.FieldView) string {
	var vals []any
	switch x := v.Value.(type) {
	case nil:
		return ""
	case []any:
		vals = x
	default:
		vals = []any{x}
	}
	out := make([]string, 0, len(vals))
	for _, e := range vals {
		switch x := e.(type) {
		case string:
			txt := x
			for _, o := range v.Options {
				if o.ID == x {
					txt = o.Name
				}
			}
			if l, ok := v.Labels[x]; ok {
				txt = l.Label
			}
			if strings.TrimSpace(txt) != "" {
				out = append(out, txt)
			}
		case float64:
			out = append(out, strconv.FormatFloat(x, 'f', -1, 64))
		case bool:
			if x {
				out = append(out, "sì")
			} else {
				out = append(out, "no")
			}
		}
	}
	txt := strings.Join(out, ", ")
	if len([]rune(txt)) > 120 {
		txt = string([]rune(txt)[:119]) + "…"
	}
	return txt
}

// MeetingInput crea o modifica una seduta.
type MeetingInput struct {
	BodyID      string `json:"body_id"`
	Title       string `json:"title"`
	ScheduledAt string `json:"scheduled_at"` // RFC 3339
	Location    string `json:"location"`
	Link        string `json:"link"`
	// Propose (default sì): alla creazione l'ordine del giorno parte dalle richieste in
	// attesa di una decisione dell'organo.
	Propose *bool `json:"propose"`
}

func (in *MeetingInput) parse() (time.Time, error) {
	in.Title, in.Location, in.Link = strings.TrimSpace(in.Title), strings.TrimSpace(in.Location), strings.TrimSpace(in.Link)
	t, err := time.Parse(time.RFC3339, in.ScheduledAt)
	if err != nil {
		return t, engine.InvalidCode("validation.governance.datetime_invalid", "scheduled_at", "data e ora non valide (RFC 3339, es. 2027-01-12T15:00:00+01:00)")
	}
	if in.Link != "" && !strings.HasPrefix(in.Link, "https://") && !strings.HasPrefix(in.Link, "http://") {
		return t, engine.InvalidCode("validation.governance.link_https", "link", "il collegamento deve iniziare con https://")
	}
	if len(in.Title) > 200 || len(in.Location) > 200 || len(in.Link) > 500 {
		return t, engine.InvalidCode("validation.governance.text_too_long", "title", "testo troppo lungo")
	}
	return t, nil
}

// CreateMeeting pianifica una seduta (presidente, segretario o governo del portafoglio)
// con la fotografia dei membri per le presenze e, di default, l'ordine del giorno proposto.
func (s *Service) CreateMeeting(ctx context.Context, tx pgx.Tx, actor engine.Actor, in MeetingInput) (*Meeting, error) {
	at, err := in.parse()
	if err != nil {
		return nil, err
	}
	b, err := s.body(ctx, tx, actor, in.BodyID)
	if err != nil {
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.NotFound("body_id", "body", "organo inesistente")
		}
		return nil, err
	}
	if !b.CanManage {
		return nil, engine.ErrForbidden
	}
	if b.Archived {
		return nil, engine.InvalidCode("validation.governance.body_archived", "body_id", "l'organo è archiviato")
	}
	if in.Title == "" {
		in.Title = "Seduta del " + b.Name
	}
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into meetings (tenant_id, id, body_id, scheduled_at, status, title, location, link, created_by)
		values (app_tenant(), $1, $2, $3, 'planned', $4, $5, $6, $7)`, id, b.ID, at, in.Title, in.Location, in.Link, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into meeting_attendance (tenant_id, meeting_id, member_id, voting, present)
		select app_tenant(), $1, e.member_id, e.voting, false from body_effective_members($2) e
		join members m on m.id = e.member_id and m.status = 'active'`, id, b.ID); err != nil {
		return nil, err
	}
	added := 0
	if in.Propose == nil || *in.Propose {
		ps, err := proposals(ctx, tx, b.ID, id)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			if err := s.addItem(ctx, tx, actor, id, b.Name, at, p.ElementID, true, PurposeDecision); err != nil {
				return nil, err
			}
			added++
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.meeting.create", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"body_id": b.ID, "scheduled_at": at, "proposed_items": added}}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// UpdateMeeting modifica titolo, data, luogo e collegamento finché la seduta non è svolta.
func (s *Service) UpdateMeeting(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in MeetingInput) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanManage {
		return nil, engine.ErrForbidden
	}
	if m.Status != Planned && m.Status != Convened {
		return nil, engine.InvalidParams("validation.governance.meeting_status_locked", "status", map[string]any{"status": StatusNames[m.Status]}, "la seduta è %s: data e luogo non si cambiano più", StatusNames[m.Status])
	}
	at, err := in.parse()
	if err != nil {
		return nil, err
	}
	if in.Title == "" {
		in.Title = m.Title
	}
	if _, err := tx.Exec(ctx, `update meetings set scheduled_at = $2, title = $3, location = $4, link = $5 where id = $1`,
		id, at, in.Title, in.Location, in.Link); err != nil {
		return nil, err
	}
	// Una seduta spostata: l'ordine del giorno e le presenze restano; la storia delle richieste lo dice
	// e i partecipanti ricevono l'avviso, anche se cambiano solo il luogo o il collegamento (notices.go).
	moved := !at.Equal(m.ScheduledAt)
	if moved {
		if err := s.agendaMoved(ctx, tx, actor, m, at); err != nil {
			return nil, err
		}
		if err := s.notifyParticipants(ctx, tx, actor, m, "moved", at, m.ScheduledAt, in.Title, in.Location, in.Link, ""); err != nil {
			return nil, err
		}
	} else if in.Location != m.Location || in.Link != m.Link {
		if err := s.notifyParticipants(ctx, tx, actor, m, "relocated", at, at, in.Title, in.Location, in.Link, ""); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.meeting.update", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{
			"scheduled_at": at, "scheduled_before": m.ScheduledAt, "location": in.Location, "location_before": m.Location, "moved": moved}}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// transitions ammessi tra gli stati della seduta (verbalizzata solo approvando il verbale).
var transitions = map[string][]string{
	Planned:  {Convened, Held, Cancelled},
	Convened: {Held, Cancelled},
}

// SetStatus convoca, segna come svolta o annulla la seduta. Per annullarla serve la motivazione:
// resta nella seduta, nella storia delle richieste all'ordine del giorno e nell'audit.
func (s *Service) SetStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, to, reason string) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanManage {
		return nil, engine.ErrForbidden
	}
	if to == Minuted {
		return nil, engine.InvalidCode("validation.governance.minutes_via_approval", "status", "la seduta diventa verbalizzata approvando il verbale")
	}
	if !slices.Contains(transitions[m.Status], to) {
		return nil, engine.InvalidValue("status", "passaggio non ammesso: da %s a %s", StatusNames[m.Status], or(StatusNames[to], to))
	}
	reason = strings.TrimSpace(reason)
	if to == Cancelled {
		if reason == "" {
			return nil, engine.Required("reason", "scrivi perché annulli la seduta: lo leggono i partecipanti")
		}
		if len([]rune(reason)) > 2000 {
			return nil, engine.TooLong("reason", 2000, "motivazione troppo lunga")
		}
	}
	if m.Status == Planned && (to == Convened || to == Held) {
		// I membri effettivi si ricalcolano alla convocazione: i gruppi possono essere cambiati
		// dopo la creazione della seduta. Le presenze già segnate restano.
		if err := refreshAttendance(ctx, tx, id, m.BodyID); err != nil {
			return nil, err
		}
		// Regia compone l'ordine del giorno (ordine del giorno automatico dell'organo): idempotente.
		if _, err := s.composeAgenda(ctx, tx, actor, m); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `update meetings set status = $2,
		convened_at = case when $2 = 'convened' then now() else convened_at end,
		held_at = case when $2 = 'held' then now() else held_at end,
		cancel_reason = case when $2 = 'cancelled' then $3 else cancel_reason end,
		cancelled_at = case when $2 = 'cancelled' then now() else cancelled_at end,
		cancelled_by = case when $2 = 'cancelled' then $4::uuid else cancelled_by end
		where id = $1`, id, to, sqlval.Nullable(reason), sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	// Chi inizia la seduta c'è: se siede nell'organo risulta presente,
	// senza doversi segnare a mano prima di contare il quorum.
	if to == Held && actor.MemberID != "" {
		if _, err := tx.Exec(ctx, `update meeting_attendance set present = true where meeting_id = $1 and member_id = $2 and not present`,
			id, actor.MemberID); err != nil {
			return nil, err
		}
	}
	// L'agenda prenotabile (booking.go): le prenotazioni seguono lo stato della seduta.
	if err := s.bookingsOnStatus(ctx, tx, actor, m, to, reason); err != nil {
		return nil, err
	}
	if to == Cancelled {
		if err := s.agendaCancelled(ctx, tx, actor, m, reason); err != nil {
			return nil, err
		}
		if err := s.notifyParticipants(ctx, tx, actor, m, "cancelled", m.ScheduledAt, m.ScheduledAt, m.Title, m.Location, m.Link, reason); err != nil {
			return nil, err
		}
	}
	payload := map[string]any{"from": m.Status, "to": to}
	if to == Cancelled {
		payload["reason"] = reason
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.meeting.status", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// refreshAttendance riallinea l'elenco dei presenti ai membri effettivi dell'organo: aggiunge
// chi è entrato, toglie chi è uscito (se non era segnato presente) e aggiorna il diritto di voto.
func refreshAttendance(ctx context.Context, tx pgx.Tx, meetingID, bodyID string) error {
	if _, err := tx.Exec(ctx, `insert into meeting_attendance (tenant_id, meeting_id, member_id, voting, present)
		select app_tenant(), $1, e.member_id, e.voting, false from body_effective_members($2) e
		join members m on m.id = e.member_id and m.status = 'active'
		on conflict (tenant_id, meeting_id, member_id) do update set voting = excluded.voting`, meetingID, bodyID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `delete from meeting_attendance a where a.meeting_id = $1 and not a.present
		and a.member_id not in (select e.member_id from body_effective_members($2) e)`, meetingID, bodyID)
	return err
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Service) addItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, body string, at time.Time, elementID string, proposed bool, purpose string) error {
	if _, err := tx.Exec(ctx, `insert into meeting_items (tenant_id, meeting_id, element_id, ordinal, proposed, purpose)
		values (app_tenant(), $1, $2, coalesce((select max(ordinal) from meeting_items where meeting_id = $1), 0) + 1, $3, $4)`,
		meetingID, elementID, proposed, purpose); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, actor.MemberID, "meeting", "agenda",
		map[string]any{"meeting_id": meetingID, "body": body, "scheduled_at": at}, nil)
}

// AddItem iscrive un elemento all'ordine del giorno, per una decisione.
func (s *Service) AddItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref string) (*Meeting, error) {
	return s.AddItemFor(ctx, tx, actor, id, ref, PurposeDecision)
}

// AddItemFor iscrive un elemento all'ordine del giorno con lo scopo indicato (vuoto = decisione).
func (s *Service) AddItemFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref, purpose string) (*Meeting, error) {
	if purpose == "" {
		purpose = PurposeDecision
	}
	if !ValidPurpose(purpose) {
		return nil, engine.InvalidValue("purpose", "scopo del punto non valido")
	}
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanManage {
		return nil, engine.ErrForbidden
	}
	if m.Status == Minuted || m.Status == Cancelled {
		return nil, engine.InvalidParams("validation.governance.agenda_closed", "status", map[string]any{"status": StatusNames[m.Status]}, "la seduta è %s: l'ordine del giorno è chiuso", StatusNames[m.Status])
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from meeting_items where meeting_id = $1 and element_id = $2)", id, el.ID).Scan(&exists); err != nil {
		return nil, err
	}
	if exists {
		return nil, engine.InvalidParams("validation.governance.agenda_item_present", "element", map[string]any{"key": el.Key}, "%s è già all'ordine del giorno", el.Key)
	}
	if err := s.addItem(ctx, tx, actor, id, m.Body, m.ScheduledAt, el.ID, false, purpose); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.meeting.item_add", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"element_id": el.ID, "purpose": purpose}}); err != nil {
		return nil, err
	}
	// A seduta già convocata i membri sanno che l'ordine del giorno è cambiato; prima della convocazione
	// lo leggeranno nella convocazione stessa.
	notified := 0
	if m.Status == Convened {
		day, hour, err := localDay(ctx, tx, m.ScheduledAt)
		if err != nil {
			return nil, err
		}
		got, err := notify.MeetingChanged(ctx, tx, notify.MeetingNotice{Event: "agenda_added", MeetingID: id, ActorID: actor.MemberID, Body: m.Body,
			Title: m.Title, Date: day, Time: hour, Location: m.Location, Link: m.Link, Item: el.Key + " " + el.Title})
		if err != nil {
			return nil, err
		}
		notified = len(got)
	}
	out, err := s.Meeting(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	out.Notified = notified
	return out, nil
}

// RemoveItem toglie un punto non ancora deciso.
func (s *Service) RemoveItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref string) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanManage {
		return nil, engine.ErrForbidden
	}
	if m.Status == Minuted {
		return nil, engine.InvalidCode("validation.governance.agenda_minuted", "status", "la seduta è verbalizzata: l'ordine del giorno non cambia più")
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, "delete from meeting_items where meeting_id = $1 and element_id = $2 and outcome is null", id, el.ID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, engine.InvalidParams("validation.governance.agenda_item_missing", "element", map[string]any{"key": el.Key}, "%s non è all'ordine del giorno o è già stato deciso", el.Key)
	}
	if err := s.bookingRemoved(ctx, tx, actor, m, el.ID); err != nil { // un punto prenotato tolto annulla la prenotazione
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.meeting.item_remove", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"element_id": el.ID}}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// Presence è la presenza di un membro.
type Presence struct {
	MemberID string `json:"member_id"`
	Present  bool   `json:"present"`
}

// SetAttendance registra presenti e assenti (convocata o svolta).
func (s *Service) SetAttendance(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, list []Presence) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanManage {
		return nil, engine.ErrForbidden
	}
	if m.Status != Convened && m.Status != Held && m.Status != Planned {
		return nil, engine.InvalidParams("validation.governance.attendance_locked", "status", map[string]any{"status": StatusNames[m.Status]}, "la seduta è %s: le presenze non si cambiano più", StatusNames[m.Status])
	}
	for _, p := range list {
		tag, err := tx.Exec(ctx, "update meeting_attendance set present = $3 where meeting_id = $1 and member_id::text = $2", id, p.MemberID, p.Present)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, engine.InvalidCode("validation.governance.attendee_not_member", "attendance", "il membro non fa parte dell'organo")
		}
	}
	if err := s.fill(ctx, tx, m); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.meeting.attendance", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"present": m.Quorum.Present, "required": m.Quorum.Required, "reached": m.Quorum.Reached}}); err != nil {
		return nil, err
	}
	return m, nil
}

// DecisionInput è la decisione dell'organo su un punto.
type DecisionInput struct {
	Decision   string `json:"decision"` // approved | approved_with_conditions | rejected | deferred | informational
	Note       string `json:"note"`
	Conditions string `json:"conditions"`
	// ConflictConfirmed: chi registra ha confermato dopo l'avviso di conflitto d'interesse: resta nell'audit.
	ConflictConfirmed bool `json:"conflict_confirmed"`
	// ConditionItems: le condizioni una per una, con responsabile e scadenza. Senza, ogni riga
	// di Conditions diventa una voce.
	ConditionItems []approval.ConditionInput `json:"condition_items"`
}

// officers sono il presidente e il segretario, da avvisare quando chi amministra agisce al loro posto.
func (m *Meeting) officers() []string {
	var out []string
	for _, p := range []*string{m.ChairID, m.SecretaryID} {
		if p != nil {
			out = append(out, *p)
		}
	}
	return out
}

// Decide registra la decisione su un punto dell'ordine del giorno. Se la richiesta ha un
// passo di approvazione attivo assegnato all'organo, la decisione lo chiude con
// approval.Service.Decide (attore: il presidente o il segretario), così la richiesta
// avanza da sola secondo la politica. Serve il quorum, salvo per la presa d'atto.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref string, in DecisionInput) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanDecide {
		return nil, engine.ErrForbidden
	}
	if m.Status != Held {
		return nil, engine.InvalidParams("validation.governance.decisions_after", "status", map[string]any{"status": StatusNames[m.Status]}, "le decisioni si registrano a seduta svolta (ora è %s)", StatusNames[m.Status])
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	if err := s.fill(ctx, tx, m); err != nil {
		return nil, err
	}
	if in.Decision != "informational" && !m.Quorum.Reached {
		return nil, engine.InvalidParams("validation.governance.quorum_missing", "quorum", map[string]any{"present": m.Quorum.Present, "required": m.Quorum.Required}, "quorum non raggiunto: presenti %d votanti su %d richiesti", m.Quorum.Present, m.Quorum.Required)
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	// D'ufficio: la motivazione (la nota o quella della richiesta) vale anche per il passo dell'organo.
	if m.ByAdmin {
		reason := strings.TrimSpace(in.Note)
		if reason == "" {
			reason = engine.ByAdminReasonOf(ctx)
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.decide", ElementID: el.ID, InPlaceOf: m.Officers,
			Members: m.officers(), Reason: reason, NeedReason: true, Extra: map[string]any{"meeting_id": id, "body": m.Body, "decision": in.Decision}}); err != nil {
			return nil, err
		}
		ctx = engine.WithByAdminReason(ctx, reason)
	}
	var decided bool
	var purpose string
	err = tx.QueryRow(ctx, "select outcome is not null, purpose from meeting_items where meeting_id = $1 and element_id = $2 for update", id, el.ID).Scan(&decided, &purpose)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidParams("validation.governance.agenda_item_absent", "element", map[string]any{"key": el.Key}, "%s non è all'ordine del giorno", el.Key)
	}
	if err != nil {
		return nil, err
	}
	if decided {
		return nil, approval.ErrNotPending
	}
	// Un punto con uno scopo diverso dalla decisione ammette solo certi esiti.
	if err := checkOutcome(purpose, in.Decision); err != nil {
		return nil, err
	}
	// Il passo dell'organo sulla richiesta (il primo ancora da decidere): solo per i punti di decisione.
	var stepID *string
	if purpose == PurposeDecision {
		err = tx.QueryRow(ctx, `select st.id from approval_steps st
			join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
			where rq.element_id = $1 and st.approver_body_id = $2 and st.decision = 'pending'
			order by st.ordinal limit 1`, el.ID, m.BodyID).Scan(&stepID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	if stepID != nil && in.Decision != "informational" {
		if err := s.approvals.Decide(ctx, tx, actor, *stepID, approval.DecideInput{
			Decision: in.Decision, Comment: in.Note, Conditions: in.Conditions, ConditionItems: in.ConditionItems, MeetingID: id,
		}); err != nil {
			return nil, err
		}
	}
	if in.Decision == "informational" {
		stepID = nil
	}
	if _, err := tx.Exec(ctx, `update meeting_items set outcome = $3, note = $4, conditions = $5, decided_by = $6, decided_at = now(), step_id = $7
		where meeting_id = $1 and element_id = $2`, id, el.ID, in.Decision, sqlval.Nullable(in.Note), sqlval.Nullable(in.Conditions), actor.MemberID, stepID); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "meeting", "decision",
		map[string]any{"meeting_id": id, "body": m.Body, "scheduled_at": m.ScheduledAt, "decision": in.Decision, "note": in.Note, "conditions": in.Conditions, "purpose": purpose}, nil); err != nil {
		return nil, err
	}
	if err := s.afterDecision(ctx, tx, actor, ItemDecision{MeetingID: id, BodyID: m.BodyID, BodyKind: m.BodyKind, ElementID: el.ID, Purpose: purpose,
		Outcome: in.Decision, Note: in.Note}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.meeting.decision", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"element_id": el.ID, "decision": in.Decision, "step_id": stepID, "present": m.Quorum.Present, "required": m.Quorum.Required,
			"conflicts": conflictsOf(m, el.ID), "conflict_confirmed": in.ConflictConfirmed}}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// SaveMinutes salva la bozza del verbale (a seduta svolta, prima dell'approvazione).
func (s *Service) SaveMinutes(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, text string) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanDecide {
		return nil, engine.ErrForbidden
	}
	if m.Status == Minuted {
		return nil, engine.InvalidCode("validation.governance.minutes_approved_locked", "status", "il verbale è approvato e non si può modificare")
	}
	if m.Status != Held {
		return nil, engine.InvalidCode("validation.governance.minutes_after_meeting", "status", "il verbale si scrive a seduta svolta")
	}
	text = strings.TrimSpace(text)
	if len(text) > 100_000 {
		return nil, engine.InvalidCode("validation.governance.text_too_long", "text", "verbale troppo lungo")
	}
	if _, err := tx.Exec(ctx, "update meetings set minutes_text = $2 where id = $1", id, sqlval.Nullable(text)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.minutes.draft", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"length": len(text)}}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// ApproveMinutes approva il verbale (il presidente): la seduta diventa verbalizzata e da
// quel momento seduta, punti, presenze e verbale sono immutabili, anche nel database.
// L'impronta SHA-256 del testo va nell'audit.
func (s *Service) ApproveMinutes(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanApprove {
		return nil, engine.ErrForbidden
	}
	if m.Status == Minuted {
		return nil, engine.InvalidCode("validation.governance.minutes_already_approved", "status", "il verbale è già approvato")
	}
	if m.Status != Held {
		return nil, engine.InvalidCode("validation.governance.minutes_approve_after", "status", "il verbale si approva a seduta svolta")
	}
	if m.ChairID == nil || *m.ChairID != actor.MemberID {
		var chair []string
		if m.ChairID != nil {
			chair = []string{*m.ChairID}
		}
		who := "chi presiede l'organo"
		if m.Chair != nil {
			who = "presidente " + *m.Chair
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.approve_minutes", InPlaceOf: who, Members: chair,
			NeedReason: true, Extra: map[string]any{"meeting_id": id, "body": m.Body}}); err != nil {
			return nil, err
		}
	}
	if err := s.fill(ctx, tx, m); err != nil {
		return nil, err
	}
	text := m.MinutesDraft
	if m.Minutes != nil && strings.TrimSpace(*m.Minutes) != "" {
		text = *m.Minutes
	}
	sum := sha256.Sum256([]byte(text))
	hash := hex.EncodeToString(sum[:])
	if _, err := tx.Exec(ctx, `update meetings set status = 'minuted', minutes_text = $2, minutes_hash = $3,
		minutes_approved_at = now(), minutes_approved_by = $4 where id = $1`, id, text, hash, actor.MemberID); err != nil {
		return nil, err
	}
	for _, it := range m.Items {
		if it.Outcome == nil {
			continue
		}
		if err := engine.AddActivity(ctx, tx, it.ElementID, actor.MemberID, "meeting", "minutes",
			map[string]any{"meeting_id": id, "body": m.Body, "scheduled_at": m.ScheduledAt}, nil); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.minutes.approve", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"sha256": hash, "items": len(m.Items), "present": m.Quorum.Present, "quorum_reached": m.Quorum.Reached}}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}
