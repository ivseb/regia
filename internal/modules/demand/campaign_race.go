package demand

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/platform/sqlval"
)

// La gara di una campagna: quali richieste competono per i soldi e quanto si propone di dare a ciascuna. Se la gara è per un
// fondo, le richieste pagate da un'area restano fuori. La proposta diventa l'importo da firmare quando la campagna si chiude.

// race sa chi è in gara e quali importi sono stati proposti.
type race struct {
	fund      string
	over      int64 // il fondo si propone per ciò che costa più di così
	proposals map[string]campaignsql.ListProposalsRow
}

func raceOf(ctx context.Context, tx pgx.Tx, x *Campaign) (*race, error) {
	q := campaignsql.New(tx)
	rc := &race{fund: x.FundID, proposals: map[string]campaignsql.ListProposalsRow{}}
	var err error
	if rc.fund != "" {
		if rc.over, err = q.FundThreshold(ctx, rc.fund); err != nil {
			return nil, err
		}
	}
	rows, err := q.ListProposals(ctx, x.ID)
	for _, r := range rows {
		rc.proposals[r.ElementID] = r
	}
	return rc, err
}

// enter dice se la richiesta è in gara e con quale importo.
func (rc *race) enter(r *campRequest, row campaignsql.ListCampaignRequestsRow) {
	switch {
	case rc.fund == "" || sqlval.Deref(row.FundID) == rc.fund:
	case row.AllocationID != nil:
		r.PaidBy = row.Payer
	case r.AskedCents > 0 && r.AskedCents+r.LaterAsked <= rc.over:
		r.PaidBy = row.RequestingUnit
	}
	if rc.fund != "" && r.PaidBy == "" && row.AllocationID != nil && sqlval.Deref(row.FundID) != rc.fund {
		r.PaidBy = r.Key // soldi messi da parte proprio per questa richiesta
	}
	r.AmountCents, r.LaterCents = r.AskedCents, r.LaterAsked
	p, ok := rc.proposals[r.ID]
	if !ok {
		return
	}
	// Il budget portato all'importo proposto, a gara chiusa, non dice più quanto la richiesta chiedeva: lo ricorda la proposta.
	settled := r.AskedCents > 0 && r.AskedCents <= p.AmountCents && r.LaterAsked <= p.LaterCents
	if exact := r.AskedCents == p.AmountCents && r.LaterAsked == p.LaterCents; settled && (exact || r.Decided) {
		r.AskedCents, r.LaterAsked = p.AskedCents, p.LaterAskedCents
	} else if r.Decided {
		return
	}
	r.Proposal = p.Note
	r.AmountCents, r.LaterCents = min(p.AmountCents, r.AmountCents), min(p.LaterCents, r.LaterCents)
}

// ProposalInput è quanto si propone di dare a una richiesta e perché meno di quanto chiede. Zero vuol dire «non ora».
type ProposalInput struct {
	AmountCents int64  `json:"amount_cents"`
	LaterCents  *int64 `json:"later_cents"`
	Note        string `json:"note"`
}

// SetProposal cambia l'importo proposto per una richiesta in gara. Lo fa chi gestisce la campagna, finché è aperta.
func (c *Campaigns) SetProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, elementID string, in ProposalInput) (*Census, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if x.Status == CampaignClosed {
		return nil, engine.InvalidCode("validation.campagna.closed", "status", "la campagna è già chiusa")
	}
	reqs, err := requestsOf(ctx, tx, x)
	if err != nil {
		return nil, err
	}
	var req *campRequest
	for i := range reqs {
		if reqs[i].ID == elementID && reqs[i].PaidBy == "" {
			req = &reqs[i]
		}
	}
	if req == nil {
		return nil, engine.ErrNotFound
	}
	later := req.LaterAsked
	switch {
	case in.LaterCents != nil:
		later = *in.LaterCents
	case in.AmountCents == 0:
		later = 0
	}
	note := strings.TrimSpace(in.Note)
	switch {
	case req.Decided:
		return nil, engine.InvalidCode("validation.campagna.proposal_decided", "amount_cents", "il budget di questa richiesta è già approvato")
	case in.AmountCents < 0 || later < 0:
		return nil, engine.InvalidCode("validation.not_negative", "amount_cents", "l'importo non può essere negativo")
	case in.AmountCents > req.AskedCents || later > req.LaterAsked:
		return nil, engine.InvalidCode("validation.campagna.proposal_over", "amount_cents", "non si può dare più di quanto la richiesta chiede: per darle di più va cambiato il suo budget")
	case len(note) > 500:
		return nil, engine.InvalidCode("validation.too_long", "note", "la nota è troppo lunga")
	}
	if err := campaignsql.New(tx).SaveProposal(ctx, campaignsql.SaveProposalParams{CampaignID: x.ID, ElementID: elementID, AmountCents: in.AmountCents,
		LaterCents: later, AskedCents: req.AskedCents, LaterAskedCents: req.LaterAsked, Note: note, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "demand.campaign.proposal", id, campaignProposal{elementID, in.AmountCents, later}); err != nil {
		return nil, err
	}
	return c.Census(ctx, tx, actor, id)
}

// settleRace porta i budget ancora in bozza di chi è dentro all'importo proposto: da qui si firma quello. I budget già inviati
// restano come sono, e chi firma può ridurli.
func (c *Campaigns) settleRace(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign, cen *Census) error {
	if c.SetDraft == nil {
		return nil
	}
	for _, it := range cen.Items {
		if !it.Inside || it.AmountSource != SourceWritten || (it.AmountCents == it.AskedCents && it.LaterCents == it.LaterAsked) {
			continue
		}
		if err := c.SetDraft(ctx, tx, actor, it.ID, x.FiscalYearID, it.AmountCents, it.LaterCents); err != nil {
			return err
		}
	}
	return nil
}

// unsettleRace riporta a quanto la richiesta chiedeva le bozze che la chiusura aveva portato all'importo proposto.
func (c *Campaigns) unsettleRace(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign) error {
	if c.SetDraft == nil {
		return nil
	}
	reqs, err := requestsOf(ctx, tx, x)
	if err != nil {
		return err
	}
	for _, r := range reqs {
		if !r.Draft || r.PaidBy != "" || (r.AmountCents == r.AskedCents && r.LaterCents == r.LaterAsked) {
			continue
		}
		if err := c.SetDraft(ctx, tx, actor, r.ID, x.FiscalYearID, r.AskedCents, r.LaterAsked); err != nil {
			return err
		}
	}
	return nil
}

// FundChoice è un fondo per cui si può fare la gara.
type FundChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Funds elenca i fondi tra cui scegliere i soldi in gara.
func (c *Campaigns) Funds(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]FundChoice, error) {
	if err := c.requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := campaignsql.New(tx).ListFunds(ctx)
	out := make([]FundChoice, len(rows))
	for i, r := range rows {
		out[i] = FundChoice(r)
	}
	return out, err
}
