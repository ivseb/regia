package demand

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// La stima che non torna: chi la verifica propone la sua, con il perché. Decide chi segue la richiesta: se la usa, la stima
// cambia ed è già verificata da chi l'ha proposta; se no, il motivo resta scritto e la verifica non si chiede più.

const maxEstimateReason = 1000

// EstimateProposal è la stima proposta da chi la verifica, finché quella della richiesta è la stessa che ha letto.
type EstimateProposal struct {
	Low    *int64 `json:"low_cents"`
	High   int64  `json:"high_cents"`
	Reason string `json:"reason"`
	By     string `json:"by"`
	At     string `json:"at"`
	// Own: l'ha proposta chi guarda. CanDecide: chi guarda può usarla o no. Mine: tocca proprio a chi guarda.
	Own       bool `json:"own"`
	CanDecide bool `json:"can_decide"`
	Mine      bool `json:"mine"`
	// Same: la stima resta quella che c'è già, perché con i soldi decisi il lavoro non si fa. Non c'è niente da scegliere: la
	// legge chi firma il budget.
	Same bool `json:"same,omitempty"`
	// Who: a chi tocca decidere.
	Who string `json:"who,omitempty"`
	// Declined: chi decide ha tenuto la stima com'era, con il motivo.
	Declined   string `json:"declined,omitempty"`
	DeclinedBy string `json:"declined_by,omitempty"`

	proposer string
}

// Open dice se la proposta aspetta una decisione.
func (p *EstimateProposal) Open() bool { return p != nil && p.Declined == "" }

// EstimateAnswer è la decisione su una stima proposta; gli importi sono quelli che la persona aveva davanti.
type EstimateAnswer struct {
	Accept bool   `json:"accept"`
	Reason string `json:"reason"`
	Low    *int64 `json:"low_cents"`
	High   int64  `json:"high_cents"`
}

// proposalOf legge la proposta che vale per la stima di adesso; nil se non c'è.
func (s *Service) proposalOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*EstimateProposal, error) {
	row, err := requestsql.New(tx).EstimateProposalOf(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := &EstimateProposal{Low: row.LowCents, High: row.HighCents, Reason: row.Reason, By: row.ByName, At: row.ProposedAt.Time.Format(time.DateOnly),
		Own: row.ProposedBy == actor.MemberID, Declined: sqlval.Deref(row.DeclinedReason), DeclinedBy: sqlval.Deref(row.DeclinedName), proposer: row.ProposedBy,
		Same: sameCents(row.LowCents, row.BaseLowCents) && sameCents(&row.HighCents, row.BaseHighCents)}
	if !p.Open() || p.Same {
		return p, nil
	}
	ids, names, err := estimateDeciders(ctx, tx, el, p.proposer)
	if err != nil {
		return nil, err
	}
	p.Who = strings.Join(names, ", ")
	if p.CanDecide, err = s.mayEditContent(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	p.CanDecide = p.CanDecide && !p.Own
	p.Mine = p.CanDecide && (len(ids) == 0 || slices.Contains(ids, actor.MemberID))
	return p, nil
}

// estimateDeciders sono le persone a cui tocca decidere su una stima proposta: chi ha in carico la richiesta o, se nessuno
// l'ha presa, chi ha un ruolo che modifica la domanda. Chi ha fatto la proposta non decide su sé stesso.
func estimateDeciders(ctx context.Context, tx pgx.Tx, el *engine.Element, proposer string) (ids, names []string, err error) {
	if a := sqlval.Deref(el.AssigneeID); a != "" && a != proposer {
		name, err := requestsql.New(tx).MemberName(ctx, a)
		return []string{a}, []string{name}, err
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapEditsDemand)
	if err != nil || len(roles) == 0 {
		return nil, nil, err
	}
	all, called, err := engine.RoleHolders(ctx, tx, el.ID, roles)
	for i, id := range all {
		if id != proposer {
			ids, names = append(ids, id), append(names, called[i])
		}
	}
	return ids, names, err
}

// ProposeEstimate registra la stima di chi la verifica e avvisa chi decide.
func (s *Service) ProposeEstimate(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, low *int64, high int64, reason string) error {
	el, err := s.openRequest(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	if err := passVerify(ctx, tx, actor, el.ID, "demand.estimate_propose"); err != nil {
		return err
	}
	if reason, err = estimateReason(reason); err != nil {
		return err
	}
	q := requestsql.New(tx)
	row, err := q.EstimateCheck(ctx, el.ID)
	if err != nil {
		return err
	}
	c, err := s.EstimateCheckOf(ctx, tx, actor, el)
	if err != nil {
		return err
	}
	if err := checkProposal(ctx, row, low, high, c.CanObject); err != nil {
		return err
	}
	if !c.Expected && !c.CanObject {
		return engine.ErrConflict
	}
	same := sameCents(row.EstimateLowCents, low) && sameCents(row.EstimateHighCents, &high)
	check := requestsql.VerifyEstimateParams{ElementID: el.ID}
	if same { // chi ripete la stima la conferma
		check.VerifiedBy = &actor.MemberID
	}
	if err := q.VerifyEstimate(ctx, check); err != nil {
		return err
	}
	if err := q.ProposeEstimate(ctx, requestsql.ProposeEstimateParams{ElementID: el.ID, LowCents: low, HighCents: high, Reason: reason, ProposedBy: actor.MemberID}); err != nil {
		return err
	}
	ids, _, err := estimateDeciders(ctx, tx, el, actor.MemberID)
	if err != nil {
		return err
	}
	event := "estimate_proposed"
	if same {
		event = "estimate_not_enough"
	}
	if err := tellEstimate(ctx, tx, actor, el, ids, event, reason); err != nil {
		return err
	}
	return auditEstimate(ctx, tx, actor, el, "demand.estimate_propose", low, &high)
}

func checkProposal(ctx context.Context, row requestsql.EstimateCheckRow, low *int64, high int64, sameAllowed bool) error {
	invalid := func(code, field string) error { return engine.InvalidCode(code, field, "%s", i18n.Tc(ctx, code)) }
	switch {
	case !row.HasEstimate:
		return invalid("validation.demand.verify_empty", "estimate")
	case high <= 0 || low != nil && *low < 0:
		return invalid("validation.demand.proposal_amount", "high_cents")
	case low != nil && *low > high:
		return invalid("validation.demand.estimate_range", "high_cents")
	case !sameAllowed && sameCents(row.EstimateLowCents, low) && sameCents(row.EstimateHighCents, &high):
		return invalid("validation.demand.proposal_same", "high_cents")
	}
	return nil
}

// AnswerEstimate decide sulla stima proposta: la usa, o tiene quella della richiesta con il motivo.
func (s *Service) AnswerEstimate(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in EstimateAnswer) error {
	el, err := s.openRequest(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	c, err := s.EstimateCheckOf(ctx, tx, actor, el)
	if err != nil {
		return err
	}
	p := c.Proposal
	if ok, err := s.mayEditContent(ctx, tx, actor, el); err != nil {
		return err
	} else if !ok || p.Open() && !p.CanDecide {
		return engine.ErrForbidden
	}
	if !p.Open() || !sameCents(p.Low, in.Low) || p.High != in.High {
		return engine.ErrConflict
	}
	if in.Accept {
		return s.acceptEstimate(ctx, tx, actor, el, p)
	}
	reason, err := estimateReason(in.Reason)
	if err != nil {
		return err
	}
	if err := requestsql.New(tx).DeclineEstimate(ctx, requestsql.DeclineEstimateParams{ElementID: el.ID, Reason: reason, DeclinedBy: actor.MemberID}); err != nil {
		return err
	}
	if err := tellEstimate(ctx, tx, actor, el, []string{p.proposer}, "estimate_declined", reason); err != nil {
		return err
	}
	return auditEstimate(ctx, tx, actor, el, "demand.estimate_decline", p.Low, &p.High)
}

// acceptEstimate scrive la stima proposta fra i dati della richiesta, con le stesse regole di una modifica a mano. Chi l'ha
// proposta l'ha già verificata.
func (s *Service) acceptEstimate(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, p *EstimateProposal) error {
	q := requestsql.New(tx)
	row, err := q.EstimateCheck(ctx, el.ID)
	if err != nil {
		return err
	}
	d := Data{EstimateLowCents: p.Low, EstimateHighCents: &p.High, Reason: new(p.By + ": " + p.Reason)}
	if p.Low == nil && row.EstimateLowCents != nil {
		d.Clear = []string{"estimate_low_cents"}
	}
	if err := s.UpdateData(ctx, tx, actor, el.ID, d); err != nil {
		return err
	}
	if err := q.VerifyEstimate(ctx, requestsql.VerifyEstimateParams{ElementID: el.ID, VerifiedBy: &p.proposer}); err != nil {
		return err
	}
	if err := q.DropEstimateProposal(ctx, el.ID); err != nil {
		return err
	}
	if err := tellEstimate(ctx, tx, actor, el, []string{p.proposer}, "estimate_accepted", ""); err != nil {
		return err
	}
	return auditEstimate(ctx, tx, actor, el, "demand.estimate_accept", p.Low, &p.High)
}

// WithdrawEstimate ritira la propria proposta finché nessuno ha deciso.
func (s *Service) WithdrawEstimate(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) error {
	el, err := s.openRequest(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	p, err := s.proposalOf(ctx, tx, actor, el)
	if err != nil {
		return err
	}
	if !p.Open() || !p.Own {
		return engine.ErrForbidden
	}
	if err := requestsql.New(tx).DropEstimateProposal(ctx, el.ID); err != nil {
		return err
	}
	return auditEstimate(ctx, tx, actor, el, "demand.estimate_withdraw", p.Low, &p.High)
}

// openRequest legge una richiesta ancora aperta che chi agisce può vedere.
func (s *Service) openRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeKey {
		return nil, engine.ErrNotFound
	}
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return nil, engine.ErrForbidden
	}
	return el, nil
}

func estimateReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", engine.Required("reason", "scrivi il motivo")
	}
	if utf8.RuneCountInString(reason) > maxEstimateReason {
		return "", engine.TooLong("reason", maxEstimateReason, "il motivo è troppo lungo (massimo %d caratteri)", maxEstimateReason)
	}
	return reason, nil
}

func sameCents(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func tellEstimate(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, to []string, event, quote string) error {
	to = slices.DeleteFunc(slices.Clone(to), func(id string) bool { return id == actor.MemberID })
	if len(to) == 0 {
		return nil
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: to},
		questionNotice{Event: event, Quote: quote})
	return err
}

func auditEstimate(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, action string, low, high *int64) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, estimateRead{Low: low, High: high})
}

// EstimateWork è una richiesta con una stima che aspetta chi guarda: da verificare, o con una proposta su cui decidere.
type EstimateWork struct {
	Element *engine.Element
	Check   EstimateCheck
}

// EstimatesToLookAt elenca le stime che aspettano chi guarda.
func (s *Service) EstimatesToLookAt(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]EstimateWork, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	verify, err := engine.RolesWith(ctx, tx, engine.CapVerifiesEstimate)
	if err != nil || len(verify) == 0 {
		return nil, err
	}
	edit, err := engine.RolesWith(ctx, tx, engine.CapEditsDemand)
	if err != nil {
		return nil, err
	}
	ids, err := requestsql.New(tx).EstimatesToLookAt(ctx, requestsql.EstimatesToLookAtParams{MemberID: actor.MemberID, Roles: append(verify, edit...)})
	if err != nil {
		return nil, err
	}
	var out []EstimateWork
	for _, id := range ids {
		el, err := s.eng.Get(ctx, tx, actor, id)
		if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		c, err := s.EstimateCheckOf(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		if c.Mine || c.Proposal != nil && c.Proposal.Mine {
			out = append(out, EstimateWork{Element: el, Check: c})
		}
	}
	return out, nil
}
