package governance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// «Proponi al comitato». Chi segue la richiesta (demand manager, PMO,
// amministratore) non può mettere un punto all'ordine del giorno: lo fa il segretario dell'organo. La proposta
// è quindi una riga con la domanda («che cosa si chiede di decidere»), un avviso al segretario (al presidente
// se manca) e una voce nel suo «Da fare» con il pulsante che la aggiunge alla prossima seduta. Il punto
// nasce con la domanda e con la descrizione breve della richiesta.

const maxProposalAsk = 2000

// ProposalBody è un organo a cui si può proporre: ha sedute in programma.
type ProposalBody struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Decider       string     `json:"decider"`      // chi mette i punti all'ordine del giorno (segretario, altrimenti presidente)
	DeciderRole   string     `json:"decider_role"` // secretary | chair
	NextMeetingID *string    `json:"next_meeting_id"`
	NextMeetingAt *time.Time `json:"next_meeting_at"`
}

// CommitteeProposal è una proposta già fatta su una richiesta.
type CommitteeProposal struct {
	ID           string     `json:"id"`
	BodyID       string     `json:"body_id"`
	Body         string     `json:"body"`
	Ask          string     `json:"ask"`
	Status       string     `json:"status"` // open | added | declined | withdrawn
	ProposedBy   string     `json:"proposed_by"`
	CreatedAt    time.Time  `json:"created_at"`
	Decider      string     `json:"decider"`
	DeciderRole  string     `json:"decider_role"`
	MeetingID    *string    `json:"meeting_id"`
	MeetingAt    *time.Time `json:"meeting_at"`
	ResolvedBy   string     `json:"resolved_by"`
	ResolvedAt   *time.Time `json:"resolved_at"`
	ResolvedNote string     `json:"resolved_note"`
	// proposedByID e CanWithdraw: chi l'ha fatta può ritirarla finché è in attesa (e chi amministra).
	ProposedByID string `json:"-"`
	CanWithdraw  bool   `json:"can_withdraw"`
}

// ProposalsView: che cosa si vede sulla richiesta.
type ProposalsView struct {
	CanPropose bool                `json:"can_propose"`
	Bodies     []ProposalBody      `json:"bodies"`
	Proposals  []CommitteeProposal `json:"proposals"`
}

// canPropose: chi segue la richiesta come demand manager o PMO, chi governa il portafoglio, l'amministratore.
func canPropose(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (bool, error) {
	if engine.ActsAsAdmin(actor) || actor.Has(rbac.PortfolioAdmin) {
		return true, nil
	}
	return engine.HasRole(ctx, tx, elementID, actor.MemberID, []string{"demand_manager", "pmo"})
}

// Proposals: le proposte della richiesta e, per chi può farne, gli organi a cui proporla.
func (s *Service) Proposals(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ProposalsView, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out := &ProposalsView{Bodies: []ProposalBody{}, Proposals: []CommitteeProposal{}}
	if out.CanPropose, err = canPropose(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	q := govsql.New(tx)
	if out.CanPropose {
		bodies, err := q.ProposalBodies(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range bodies {
			out.Bodies = append(out.Bodies, ProposalBody{ID: r.ID, Name: r.Name, Decider: r.Decider, DeciderRole: r.DeciderRole,
				NextMeetingID: &r.NextMeetingID, NextMeetingAt: &r.NextMeetingAt})
		}
	}
	rows, err := q.ElementProposals(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Proposals = append(out.Proposals, CommitteeProposal{ID: r.ID, BodyID: r.BodyID, Body: r.Body, Ask: r.Ask, Status: r.Status,
			ProposedBy: r.ProposedBy, CreatedAt: r.CreatedAt, Decider: r.Decider, DeciderRole: r.DeciderRole, MeetingID: r.MeetingID,
			MeetingAt: r.MeetingAt, ResolvedBy: r.ResolvedBy, ResolvedAt: r.ResolvedAt, ResolvedNote: r.ResolvedNote, ProposedByID: r.ProposedByID})
	}
	for i := range out.Proposals {
		p := &out.Proposals[i]
		p.CanWithdraw = p.Status == "open" && ((actor.MemberID != "" && p.ProposedByID == actor.MemberID) || engine.ActsAsAdmin(actor) || actor.Has(rbac.PortfolioAdmin))
	}
	return out, nil
}

// Propose registra la proposta e avvisa il segretario dell'organo (il presidente, se manca il segretario).
func (s *Service) Propose(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, bodyID, ask string) (*ProposalsView, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	ok, err := canPropose(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	ask = strings.TrimSpace(ask)
	if ask == "" {
		return nil, engine.Required("ask", "scrivi che cosa chiedi di decidere al comitato")
	}
	if len([]rune(ask)) > maxProposalAsk {
		return nil, engine.TooLong("ask", maxProposalAsk, "testo troppo lungo (massimo %d caratteri)", maxProposalAsk)
	}
	if !uuidRe.MatchString(bodyID) {
		return nil, engine.Required("body_id", "scegli il comitato")
	}
	q := govsql.New(tx)
	body, err := q.ProposalBody(ctx, bodyID)
	if errors.Is(err, pgx.ErrNoRows) || body.Archived {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	name := body.Name
	decider := body.SecretaryID
	if decider == nil {
		decider = body.ChairID
	}
	if decider == nil {
		return nil, engine.InvalidParams("validation.governance.proposal_no_officer", "body_id", map[string]any{"body": name},
			"«%s» non ha né segretario né presidente: indicalo nella configurazione dell'organo", name)
	}
	upcoming, err := q.BodyHasUpcomingMeeting(ctx, bodyID)
	if err != nil {
		return nil, err
	}
	if !upcoming {
		return nil, engine.InvalidParams("validation.governance.proposal_no_meeting", "body_id", map[string]any{"body": name},
			"«%s» non ha sedute in programma", name)
	}
	id, err := q.CreateProposal(ctx, govsql.CreateProposalParams{ElementID: el.ID, BodyID: bodyID, ProposedBy: sqlval.OptionalString(actor.MemberID), Ask: ask})
	if err != nil {
		if strings.Contains(err.Error(), "meeting_proposals_open_uq") {
			return nil, engine.InvalidParams("validation.governance.proposal_open", "body_id", map[string]any{"body": name},
				"%s è già stata proposta a «%s» e attende il segretario", el.Key, name)
		}
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: el.ID, ActorID: actor.MemberID, Members: []string{*decider}},
		struct {
			Event      string `json:"event"`
			ProposalID string `json:"proposal_id"`
			Body       string `json:"body"`
			Ask        string `json:"ask"`
		}{"proposal", id, name, ask}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.proposal.create", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		BodyID     string `json:"body_id"`
		ProposalID string `json:"proposal_id"`
	}{bodyID, id}); err != nil {
		return nil, err
	}
	return s.Proposals(ctx, tx, actor, el.ID)
}

// proposalRow è la proposta aperta su cui si decide, con il blocco di riga.
type proposalRow struct {
	id, elementID, bodyID, body, ask, status string
	proposedBy                               *string
	secretary, chair                         *string
}

func (s *Service) lockProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*proposalRow, error) {
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	r, err := govsql.New(tx).LockProposal(ctx, id)
	p := proposalRow{id: r.ID, elementID: r.ElementID, bodyID: r.BodyID, body: r.Body, ask: r.Ask, status: r.Status,
		proposedBy: r.ProposedBy, secretary: r.SecretaryID, chair: r.ChairID}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// Lo decide chi tiene l'organo (segretario o presidente), chi governa il portafoglio e l'amministratore.
	officer := (p.secretary != nil && *p.secretary == actor.MemberID) || (p.chair != nil && *p.chair == actor.MemberID)
	if !officer && !actor.Has(rbac.PortfolioAdmin) && !engine.ActsAsAdmin(actor) {
		return nil, engine.ErrForbidden
	}
	if p.status != "open" {
		return nil, engine.InvalidCode("validation.governance.proposal_closed", "id", "la proposta è già stata trattata")
	}
	return &p, nil
}

// AddProposal mette la proposta all'ordine del giorno della prossima seduta dell'organo (o di quella indicata).
func (s *Service) AddProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, meetingID string) (*Meeting, error) {
	p, err := s.lockProposal(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	q := govsql.New(tx)
	if meetingID == "" {
		meetingID, err = q.NextBodyMeeting(ctx, p.bodyID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidParams("validation.governance.proposal_no_meeting", "meeting", map[string]any{"body": p.body},
				"«%s» non ha sedute in programma: fissane una dal calendario degli organi", p.body)
		}
		if err != nil {
			return nil, err
		}
	}
	already, err := q.ElementOnAgenda(ctx, govsql.ElementOnAgendaParams{MeetingID: meetingID, ElementID: p.elementID})
	if err != nil {
		return nil, err
	}
	var m *Meeting
	if already {
		if m, err = s.Meeting(ctx, tx, actor, meetingID); err != nil {
			return nil, err
		}
	} else if m, err = s.AddItemFor(ctx, tx, actor, meetingID, p.elementID, PurposeDecision); err != nil {
		return nil, err
	}
	if m.BodyID != p.bodyID {
		return nil, engine.InvalidValue("meeting", "la seduta non è dell'organo a cui è stata proposta")
	}
	if err := q.SetItemAsk(ctx, govsql.SetItemAskParams{MeetingID: meetingID, ElementID: p.elementID, Ask: &p.ask}); err != nil {
		return nil, err
	}
	if err := q.ProposalAdded(ctx, govsql.ProposalAddedParams{ID: id, MeetingID: &meetingID, ResolvedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if p.proposedBy != nil {
		day, hour, err := localDay(ctx, tx, m.ScheduledAt)
		if err != nil {
			return nil, err
		}
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: p.elementID, ActorID: actor.MemberID, Members: []string{*p.proposedBy}},
			struct {
				Event     string `json:"event"`
				MeetingID string `json:"meeting_id"`
				Body      string `json:"body"`
				Title     string `json:"title"`
				Date      string `json:"date"`
				Time      string `json:"time"`
			}{"proposal_added", meetingID, p.body, m.Title, day, hour}); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.proposal.add", EntityType: "meeting", EntityID: meetingID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		ProposalID string `json:"proposal_id"`
		ElementID  string `json:"element_id"`
	}{id, p.elementID}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, meetingID)
}

// DeclineProposal: il segretario non la mette all'ordine del giorno e dice perché; chi l'ha proposta lo legge.
func (s *Service) DeclineProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, note string) error {
	p, err := s.lockProposal(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return engine.Required("note", "scrivi perché non la metti all'ordine del giorno: lo legge chi l'ha proposta")
	}
	if len([]rune(note)) > 2000 {
		return engine.TooLong("note", 2000, "motivazione troppo lunga")
	}
	if err := govsql.New(tx).ProposalDeclined(ctx, govsql.ProposalDeclinedParams{ID: id, ResolvedBy: sqlval.OptionalString(actor.MemberID), Note: note}); err != nil {
		return err
	}
	if p.proposedBy != nil {
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: p.elementID, ActorID: actor.MemberID, Members: []string{*p.proposedBy}},
			struct {
				Event  string `json:"event"`
				Body   string `json:"body"`
				Reason string `json:"reason"`
			}{"proposal_declined", p.body, note}); err != nil {
			return err
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.proposal.decline", EntityType: "meeting_proposal", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		ElementID string `json:"element_id"`
	}{p.elementID})
}

// WithdrawProposal: chi ha fatto la proposta (o chi amministra) la ritira finché è in attesa; il segretario
// dell'organo, che l'aveva tra le cose da fare, lo legge in un avviso.
func (s *Service) WithdrawProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*ProposalsView, error) {
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	q := govsql.New(tx)
	r, err := q.LockProposalWithdraw(ctx, id)
	elementID, bodyID, body, status := r.ElementID, r.BodyID, r.Body, r.Status
	proposedBy, secretary, chair := r.ProposedBy, r.SecretaryID, r.ChairID
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	mine := actor.MemberID != "" && proposedBy != nil && *proposedBy == actor.MemberID
	if !mine && !engine.ActsAsAdmin(actor) && !actor.Has(rbac.PortfolioAdmin) {
		return nil, engine.ErrForbidden
	}
	if status != "open" {
		return nil, engine.InvalidCode("validation.governance.proposal_closed", "id", "la proposta è già stata trattata")
	}
	if err := q.ProposalWithdrawn(ctx, govsql.ProposalWithdrawnParams{ID: id, ResolvedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	decider := secretary
	if decider == nil {
		decider = chair
	}
	if decider != nil && *decider != actor.MemberID {
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: elementID, ActorID: actor.MemberID, Members: []string{*decider}},
			struct {
				Event string `json:"event"`
				Body  string `json:"body"`
			}{"proposal_withdrawn", body}); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.proposal.withdraw", EntityType: "meeting_proposal", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		ElementID  string `json:"element_id"`
		BodyID     string `json:"body_id"`
		ByProposer bool   `json:"by_proposer"`
	}{elementID, bodyID, mine}); err != nil {
		return nil, err
	}
	return s.Proposals(ctx, tx, actor, elementID)
}
