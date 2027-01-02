package demand

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/engine/visibility"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Che cosa succede quando una campagna è approvata tutta insieme. Ogni richiesta va avanti per conto suo: una che non può
// (manca un dato, i soldi non bastano) resta indietro con il motivo e non ferma le altre.

// CampaignGrant è quanto la campagna approvata dà a una richiesta, per chi tiene i budget.
type CampaignGrant struct {
	ElementID, FiscalYearID string
	FundID                  string
	AmountCents, LaterCents int64
	Note                    string
	ApprovedBy              string
}

// approvalClosed applica la decisione sulla campagna: un sì avvia le richieste, un no lascia la campagna chiusa com'è.
func (c *Campaigns) approvalClosed(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	id, err := campaignsql.New(tx).CampaignOfApproval(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if outcome == "approved" || outcome == "approved_with_conditions" {
		return c.applyApproval(ctx, tx, actor, id)
	}
	if outcome == "cancelled" { // ritirata: chi doveva decidere lo sa già
		return nil
	}
	return c.tellDecided(ctx, tx, actor, id, campaignDecision{Outcome: outcome, Reason: comment})
}

// applyApproval avvia le richieste dentro. Anche quelle riservate che chi decide non può aprire: le ha decise con le altre.
func (c *Campaigns) applyApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	return visibility.WithFullView(ctx, tx, func() error { return c.startAll(ctx, tx, actor, id) })
}

func (c *Campaigns) startAll(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	q := campaignsql.New(tx)
	if err := q.MarkCampaignApproved(ctx, campaignsql.MarkCampaignApprovedParams{ID: id, ApprovedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	row, err := q.GetCampaign(ctx, id)
	if err != nil {
		return err
	}
	st, err := q.CampaignApprovalState(ctx, id)
	if err != nil {
		return err
	}
	won, err := c.won(ctx, tx, id)
	if err != nil {
		return err
	}
	res := campaignDecision{Outcome: "approved"}
	note := approvedNote(ctx, row.Title, *st.ApprovedAt)
	for _, r := range won {
		amount := CampaignGrant{ElementID: r.ElementID, FiscalYearID: row.FiscalYearID, FundID: sqlval.Deref(row.FundID),
			AmountCents: r.AmountCents, LaterCents: r.LaterCents, Note: note, ApprovedBy: actor.MemberID}
		reason, err := c.start(ctx, tx, actor, amount, st.ApproveTo)
		if err != nil {
			return err
		}
		if reason == nil {
			res.Started++
			continue
		}
		res.Left++
		params, err := json.Marshal(reason.Params)
		if err != nil {
			return err
		}
		if err := q.AddLeftover(ctx, campaignsql.AddLeftoverParams{CampaignID: id, ElementID: r.ElementID, Reason: reason.Msg, Code: reason.Code, Params: params}); err != nil {
			return err
		}
	}
	if err := audited(ctx, tx, actor, "demand.campaign.approve", id, campaignApproved{Started: res.Started, Left: res.Left}); err != nil {
		return err
	}
	return c.tellDecided(ctx, tx, actor, id, res)
}

// start approva il budget di una richiesta e la porta nella fase scelta; restituisce perché non è andata avanti, nil se è
// andata. Il budget approvato resta anche se poi il passaggio non riesce.
func (c *Campaigns) start(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CampaignGrant, to string) (*engine.ValidationError, error) {
	el, err := c.eng.Get(ctx, tx, engine.SystemReader, in.ElementID)
	if errors.Is(err, engine.ErrNotFound) {
		return nil, nil // cancellata dopo la chiusura
	}
	if err != nil {
		return nil, err
	}
	fl, err := c.eng.FlowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	switch {
	case el.StateCategory == "done" || el.StateCategory == "cancelled":
		return &engine.ValidationError{Field: "state", Code: "validation.campagna.approval_over", Params: i18n.P{"state": el.State},
			Msg: fmt.Sprintf("è in «%s»: non c'è più niente da avviare", el.State)}, nil
	case engine.PathIndex(fl.States, el.State) < 0:
		return &engine.ValidationError{Field: "state", Code: "validation.campagna.approval_stopped", Params: i18n.P{"state": el.State},
			Msg: fmt.Sprintf("è ferma in «%s»", el.State)}, nil
	}
	if c.ApproveBudget != nil {
		if reason, err := attempt(ctx, tx, func(sp pgx.Tx) error { return c.ApproveBudget(ctx, sp, actor, in) }); err != nil || reason != nil {
			return reason, err
		}
	}
	if to == "" {
		return nil, nil
	}
	return attempt(ctx, tx, func(sp pgx.Tx) error { return c.advance(ctx, sp, actor, el, fl, to, in.Note) })
}

// advance porta la richiesta nella fase scelta. Se lì aspettava già una firma, la decisione vale anche per quella; se l'ha già
// superata non c'è niente da fare. Non servono i ruoli del passaggio, perché ha deciso la campagna, ma i controlli sì.
func (c *Campaigns) advance(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, fl *engine.Flow, to, note string) error {
	if done, err := c.approvals.CoverGate(ctx, tx, actor, el.ID, to, note); err != nil || done {
		return err
	}
	if target := engine.PathIndex(fl.States, to); target >= 0 && engine.PathIndex(fl.States, el.State) >= target {
		return nil
	}
	if !reaches(fl, el.State, to) {
		return engine.InvalidParam("validation.campagna.approval_not_ready", "state", "state", el.State,
			"è ancora in «%s»: portala avanti, per l'approvazione vale già quella della campagna", el.State)
	}
	_, err := c.eng.Transition(ctx, tx, actor, el.ID, to, note, engine.TransitionOpts{Rule: true})
	return err
}

// reaches dice se il processo prevede un passaggio diretto tra le due fasi.
func reaches(fl *engine.Flow, from, to string) bool {
	for _, tr := range fl.W.Transitions {
		if !strings.EqualFold(tr.To, to) {
			continue
		}
		for _, f := range tr.From {
			if f == "*" || strings.EqualFold(f, from) {
				return true
			}
		}
	}
	return false
}

// attempt esegue un passo in un punto di salvataggio: se non si può fare, lo annulla e ne dice il motivo.
func attempt(ctx context.Context, tx pgx.Tx, do func(pgx.Tx) error) (*engine.ValidationError, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	err = do(sp)
	if err == nil {
		return nil, sp.Commit(ctx)
	}
	if e := sp.Rollback(ctx); e != nil {
		return nil, e
	}
	var v *engine.ValidationError
	if errors.As(err, &v) {
		return v, nil
	}
	return nil, err
}

// won: le richieste dentro la campagna, come le ha fissate la chiusura.
func (c *Campaigns) won(ctx context.Context, tx pgx.Tx, id string) ([]BaselineRow, error) {
	b, err := campaignsql.New(tx).ClosingBaseline(ctx, id)
	if err != nil {
		return nil, err
	}
	photo, err := c.baseline(ctx, tx, b, true)
	if err != nil {
		return nil, err
	}
	var in []BaselineRow
	for _, r := range photo.Rows {
		if r.Inside {
			in = append(in, r)
		}
	}
	return in, nil
}

func approvedNote(ctx context.Context, title string, day time.Time) string {
	return i18n.Tc(ctx, "demand.approval.note", i18n.P{"campaign": title, "day": day.Format("02/01/2006")})
}

// gateDecided dice al motore delle approvazioni che il passaggio di una richiesta è già stato deciso con la sua campagna.
func gateDecided(ctx context.Context, tx pgx.Tx, el *engine.Element, stage string) (*approval.Decided, error) {
	if el.TypeKey != TypeKey {
		return nil, nil
	}
	r, err := campaignsql.New(tx).DecidedForGate(ctx, campaignsql.DecidedForGateParams{ElementID: el.ID, Stage: stage})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &approval.Decided{Note: approvedNote(ctx, r.Title, *r.ApprovedAt), By: r.ApprovedBy}, nil
}

// approvalAhead è la fase del percorso, da quella in cui sta la richiesta in poi, in cui il processo chiede un'approvazione.
func approvalAhead(fl *engine.Flow, state string) string {
	now := engine.PathIndex(fl.States, state)
	for _, s := range fl.States {
		if s.OffPath || engine.PathIndex(fl.States, s.Name) < now {
			continue
		}
		for _, tr := range fl.W.Transitions {
			if tr.Approval == "stage_gate" && strings.EqualFold(tr.To, s.Name) {
				return s.Name
			}
		}
	}
	return ""
}

// campaignDecision è l'esito raccontato a chi aveva chiesto l'approvazione.
type campaignDecision struct {
	Outcome string `json:"outcome"`
	Started int    `json:"started"`
	Left    int    `json:"left"`
	Reason  string `json:"reason,omitempty"`
}

func (c *Campaigns) tellDecided(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, d campaignDecision) error {
	q := campaignsql.New(tx)
	row, err := q.GetCampaign(ctx, id)
	if err != nil {
		return err
	}
	st, err := q.CampaignApprovalState(ctx, id)
	if err != nil || st.AskedBy == "" || st.AskedBy == actor.MemberID {
		return err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindProject, []string{st.AskedBy}, struct {
		campaignNotification
		campaignDecision
	}{campaignFromRow(row).notification(notify.CampaignDecided), d})
	return err
}
