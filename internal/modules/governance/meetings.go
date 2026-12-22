package governance

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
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
	rows, err := govsql.New(tx).ListMeetings(ctx, govsql.ListMeetingsParams{FromAt: from, ToAt: to, BodyID: bodyID})
	if err != nil {
		return nil, err
	}
	out := make([]Summary, len(rows))
	for i, r := range rows {
		out[i] = Summary{ID: r.ID, BodyID: r.BodyID, Body: r.Body, BodyKind: r.BodyKind, Title: r.Title, ScheduledAt: r.ScheduledAt, Location: r.Location,
			Link: r.Link, Status: r.Status, Items: int(r.Items), Decided: int(r.Decided)}
	}
	return out, nil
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
	q := govsql.New(tx)
	r, err := readHead(ctx, q, id, lock)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m := &Meeting{actor: actor, ID: r.ID, BodyID: r.BodyID, Body: r.Body, BodyKind: r.BodyKind, Title: r.Title, ScheduledAt: r.ScheduledAt, Location: r.Location,
		Link: r.Link, Status: r.Status, ConvenedAt: r.ConvenedAt, HeldAt: r.HeldAt, ChairID: r.ChairID, Chair: r.Chair, SecretaryID: r.SecretaryID,
		Secretary: r.Secretary, Minutes: r.MinutesText, MinutesApprovedAt: r.MinutesApprovedAt, MinutesApprovedBy: r.MinutesApprovedBy,
		MinutesHash: r.MinutesHash, localTime: r.LocalTime.Time, CancelReason: r.CancelReason, CancelledAt: r.CancelledAt, CancelledBy: r.CancelledBy}
	if r.Quorum != nil {
		quorum := int(*r.Quorum)
		m.quorumSetting = &quorum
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

// readHead legge la testata della seduta, con il blocco di riga se serve scriverla.
func readHead(ctx context.Context, q *govsql.Queries, id string, lock bool) (govsql.MeetingHeadRow, error) {
	if !lock {
		return q.MeetingHead(ctx, id)
	}
	locked, err := q.MeetingHeadLocked(ctx, id)
	return govsql.MeetingHeadRow(locked), err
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
	q := govsql.New(tx)
	items, err := q.MeetingItems(ctx, govsql.MeetingItemsParams{BodyID: m.BodyID, MeetingID: m.ID})
	if err != nil {
		return err
	}
	m.Items = make([]Item, len(items))
	for i, r := range items {
		m.Items[i] = Item{Ordinal: int(r.Ordinal), ElementID: r.ElementID, Key: r.Key, Title: r.Title, State: r.State, StateCategory: r.StateCategory,
			IsMandatory: r.IsMandatory, AmountCents: r.AmountCents, Score: r.Score, Proposed: r.Proposed, StepActive: r.StepActive, Outcome: r.Outcome,
			Note: r.Note, Conditions: r.Conditions, DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt, Purpose: r.Purpose, TypeKey: r.TypeKey,
			TypeName: r.TypeName, Ask: r.Ask, Summary: r.Summary}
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
	att, err := q.MeetingAttendance(ctx, m.ID)
	if err != nil {
		return err
	}
	m.Attendance = make([]Attendee, len(att))
	for i, r := range att {
		m.Attendance[i] = Attendee{MemberID: r.MemberID, Name: r.DisplayName, Voting: r.Voting, Present: r.Present}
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
	rows, err := govsql.New(tx).BodyProposals(ctx, govsql.BodyProposalsParams{BodyID: bodyID, MeetingID: meetingID})
	if err != nil {
		return nil, err
	}
	out := make([]Proposal, len(rows))
	for i, r := range rows {
		out[i] = Proposal{ElementID: r.ElementID, Key: r.Key, Title: r.Title, State: r.State, IsMandatory: r.IsMandatory, AmountCents: r.AmountCents,
			Score: r.Score, RequestedAt: r.RequestedAt, TypeKey: r.TypeKey, TypeName: r.TypeName}
	}
	return out, nil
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
	q := govsql.New(tx)
	if err := q.InsertMeeting(ctx, govsql.InsertMeetingParams{ID: id, BodyID: b.ID, ScheduledAt: at, Title: in.Title, Location: in.Location,
		Link: in.Link, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := q.SeedAttendance(ctx, govsql.SeedAttendanceParams{MeetingID: id, BodyID: b.ID}); err != nil {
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
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.create", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			BodyID        string    `json:"body_id"`
			ScheduledAt   time.Time `json:"scheduled_at"`
			ProposedItems int       `json:"proposed_items"`
		}{b.ID, at, added}); err != nil {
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
	if err := govsql.New(tx).UpdateMeeting(ctx, govsql.UpdateMeetingParams{ID: id, ScheduledAt: at, Title: in.Title, Location: in.Location, Link: in.Link}); err != nil {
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
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.update", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			ScheduledAt     time.Time `json:"scheduled_at"`
			ScheduledBefore time.Time `json:"scheduled_before"`
			Location        string    `json:"location"`
			LocationBefore  string    `json:"location_before"`
			Moved           bool      `json:"moved"`
		}{at, m.ScheduledAt, in.Location, m.Location, moved}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// transitions ammessi tra gli stati della seduta (verbalizzata solo approvando il verbale).
var transitions = map[string][]string{
	Planned:  {Convened, Held, Cancelled},
	Convened: {Held, Cancelled},
}
