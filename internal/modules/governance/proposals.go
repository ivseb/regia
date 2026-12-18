package governance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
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
	if out.CanPropose {
		rows, err := tx.Query(ctx, `select b.id::text, b.name, coalesce(sec.display_name, ch.display_name, ''),
			case when b.secretary_id is not null then 'secretary' else 'chair' end, nm.id::text, nm.scheduled_at
			from governance_bodies b
			left join members sec on sec.tenant_id = b.tenant_id and sec.id = b.secretary_id
			left join members ch on ch.tenant_id = b.tenant_id and ch.id = b.chair_id
			join lateral (select m.id, m.scheduled_at from meetings m where m.tenant_id = b.tenant_id and m.body_id = b.id
				and m.status in ('planned', 'convened') and m.scheduled_at >= now() order by m.scheduled_at limit 1) nm on true
			where not b.archived order by b.name`)
		if err != nil {
			return nil, err
		}
		if out.Bodies, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ProposalBody]); err != nil {
			return nil, err
		}
	}
	rows, err := tx.Query(ctx, `select p.id::text, p.body_id::text, b.name, p.ask, p.status, coalesce(pb.display_name, ''), p.created_at,
		       coalesce(sec.display_name, ch.display_name, ''), case when b.secretary_id is not null then 'secretary' else 'chair' end, p.meeting_id::text, m.scheduled_at,
		       coalesce(rb.display_name, ''), p.resolved_at, p.resolved_note, coalesce(p.proposed_by::text, ''), false
		from meeting_proposals p
		join governance_bodies b on b.tenant_id = p.tenant_id and b.id = p.body_id
		left join members pb on pb.tenant_id = p.tenant_id and pb.id = p.proposed_by
		left join members sec on sec.tenant_id = b.tenant_id and sec.id = b.secretary_id
		left join members ch on ch.tenant_id = b.tenant_id and ch.id = b.chair_id
		left join meetings m on m.tenant_id = p.tenant_id and m.id = p.meeting_id
		left join members rb on rb.tenant_id = p.tenant_id and rb.id = p.resolved_by
		where p.element_id = $1 order by (p.status = 'open') desc, p.created_at desc`, el.ID)
	if err != nil {
		return nil, err
	}
	if out.Proposals, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CommitteeProposal]); err != nil {
		return nil, err
	}
	if out.Proposals == nil {
		out.Proposals = []CommitteeProposal{}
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
	var name string
	var secretary, chair *string
	var archived bool
	err = tx.QueryRow(ctx, `select name, secretary_id::text, chair_id::text, archived from governance_bodies where id = $1`, bodyID).Scan(&name, &secretary, &chair, &archived)
	if errors.Is(err, pgx.ErrNoRows) || archived {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	decider := secretary
	if decider == nil {
		decider = chair
	}
	if decider == nil {
		return nil, engine.InvalidParams("validation.governance.proposal_no_officer", "body_id", map[string]any{"body": name},
			"«%s» non ha né segretario né presidente: indicalo nella configurazione dell'organo", name)
	}
	var upcoming bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from meetings where body_id = $1 and status in ('planned', 'convened') and scheduled_at >= now())`, bodyID).Scan(&upcoming); err != nil {
		return nil, err
	}
	if !upcoming {
		return nil, engine.InvalidParams("validation.governance.proposal_no_meeting", "body_id", map[string]any{"body": name},
			"«%s» non ha sedute in programma", name)
	}
	var id string
	err = tx.QueryRow(ctx, `insert into meeting_proposals (tenant_id, element_id, body_id, proposed_by, ask)
		values (app_tenant(), $1, $2, $3::uuid, $4) returning id::text`, el.ID, bodyID, sqlval.Nullable(actor.MemberID), ask).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "meeting_proposals_open_uq") {
			return nil, engine.InvalidParams("validation.governance.proposal_open", "body_id", map[string]any{"body": name},
				"%s è già stata proposta a «%s» e attende il segretario", el.Key, name)
		}
		return nil, err
	}
	if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: el.ID, ActorID: actor.MemberID, Members: []string{*decider},
		Payload: map[string]any{"event": "proposal", "proposal_id": id, "body": name, "ask": ask}}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.proposal.create", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"body_id": bodyID, "proposal_id": id}}); err != nil {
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
	var p proposalRow
	err := tx.QueryRow(ctx, `select p.id::text, p.element_id::text, p.body_id::text, b.name, p.ask, p.status, p.proposed_by::text, b.secretary_id::text, b.chair_id::text
		from meeting_proposals p join governance_bodies b on b.tenant_id = p.tenant_id and b.id = p.body_id
		where p.id = $1 for update of p`, id).Scan(&p.id, &p.elementID, &p.bodyID, &p.body, &p.ask, &p.status, &p.proposedBy, &p.secretary, &p.chair)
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
	if meetingID == "" {
		err := tx.QueryRow(ctx, `select id::text from meetings where body_id = $1 and status in ('planned', 'convened') and scheduled_at >= now()
			order by scheduled_at limit 1`, p.bodyID).Scan(&meetingID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidParams("validation.governance.proposal_no_meeting", "meeting", map[string]any{"body": p.body},
				"«%s» non ha sedute in programma: fissane una dal calendario degli organi", p.body)
		}
		if err != nil {
			return nil, err
		}
	}
	var already bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from meeting_items where meeting_id = $1 and element_id = $2)`, meetingID, p.elementID).Scan(&already); err != nil {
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
	if _, err := tx.Exec(ctx, `update meeting_items set ask = $3 where meeting_id = $1 and element_id = $2`, meetingID, p.elementID, p.ask); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update meeting_proposals set status = 'added', meeting_id = $2, resolved_by = $3::uuid, resolved_at = now() where id = $1`,
		id, meetingID, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if p.proposedBy != nil {
		day, hour, err := localDay(ctx, tx, m.ScheduledAt)
		if err != nil {
			return nil, err
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: p.elementID, ActorID: actor.MemberID, Members: []string{*p.proposedBy},
			Payload: map[string]any{"event": "proposal_added", "meeting_id": meetingID, "body": p.body, "title": m.Title, "date": day, "time": hour}}); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.proposal.add", EntityType: "meeting", EntityID: meetingID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"proposal_id": id, "element_id": p.elementID}}); err != nil {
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
	if _, err := tx.Exec(ctx, `update meeting_proposals set status = 'declined', resolved_by = $2::uuid, resolved_at = now(), resolved_note = $3 where id = $1`,
		id, sqlval.Nullable(actor.MemberID), note); err != nil {
		return err
	}
	if p.proposedBy != nil {
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: p.elementID, ActorID: actor.MemberID, Members: []string{*p.proposedBy},
			Payload: map[string]any{"event": "proposal_declined", "body": p.body, "reason": note}}); err != nil {
			return err
		}
	}
	return audit.Append(ctx, tx, audit.Event{Action: "governance.proposal.decline", EntityType: "meeting_proposal", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"element_id": p.elementID}})
}

// WithdrawProposal: chi ha fatto la proposta (o chi amministra) la ritira finché è in attesa; il segretario
// dell'organo, che l'aveva tra le cose da fare, lo legge in un avviso.
func (s *Service) WithdrawProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*ProposalsView, error) {
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	var elementID, bodyID, body, status, ref string
	var proposedBy, secretary, chair *string
	err := tx.QueryRow(ctx, `select p.element_id::text, p.body_id::text, b.name, p.status, e.ref, p.proposed_by::text, b.secretary_id::text, b.chair_id::text
		from meeting_proposals p join governance_bodies b on b.tenant_id = p.tenant_id and b.id = p.body_id
		join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id
		where p.id = $1 for update of p`, id).Scan(&elementID, &bodyID, &body, &status, &ref, &proposedBy, &secretary, &chair)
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
	if _, err := tx.Exec(ctx, `update meeting_proposals set status = 'withdrawn', resolved_by = $2::uuid, resolved_at = now() where id = $1`,
		id, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	decider := secretary
	if decider == nil {
		decider = chair
	}
	if decider != nil && *decider != actor.MemberID {
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: elementID, ActorID: actor.MemberID, Members: []string{*decider},
			Payload: map[string]any{"event": "proposal_withdrawn", "body": body}}); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.proposal.withdraw", EntityType: "meeting_proposal", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"element_id": elementID, "body_id": bodyID, "by_proposer": mine}}); err != nil {
		return nil, err
	}
	return s.Proposals(ctx, tx, actor, elementID)
}
