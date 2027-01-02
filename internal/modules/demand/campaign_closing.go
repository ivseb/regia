package demand

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/platform/i18n"
)

// Ciò che circonda la chiusura di una campagna: da quando si può, perché una richiesta rimasta fuori si sposta, che cosa
// resta deciso dopo e come si torna indietro.

func init() {
	i18n.Register(map[string]i18n.Msg{
		"demand.approval.label": {It: "Campagna delle richieste {year}", En: "Demand campaign {year}"},
		"demand.approval.note": {
			It: "Deciso con la campagna «{campaign}», approvata il {day}",
			En: "Decided with the “{campaign}” campaign, approved on {day}"},
		"demand.closing.over": {
			It: "Oltre il budget della campagna {year}",
			En: "Beyond the budget of the {year} campaign"},
		"demand.closing.not_now": {
			It: "Non ora: deciso in «{campaign}»",
			En: "Not now: decided in “{campaign}”"},
	})
}

// closing completa la campagna con ciò che serve a chiuderla o a riaprirla.
func (x *Campaign) closing(ctx context.Context, tx pgx.Tx, actor engine.Actor, ap *approval.Service) (err error) {
	switch x.Status {
	case CampaignOpen:
		if x.ClosesFrom = consolidationStart(x.Phases, day(time.Now().UTC())); x.ClosesFrom != nil {
			x.CanCloseEarly = x.CanManage && actor.Has("tenant.admin")
		}
	case CampaignClosed:
		if x.BudgetsSent, err = campaignsql.New(tx).BudgetsSentSinceClosing(ctx, x.ID); err == nil {
			err = x.approval(ctx, tx, actor, ap)
		}
	}
	return err
}

// consolidationStart è il giorno da cui la campagna si può chiudere, se non è ancora arrivato; nil se si può già.
func consolidationStart(ph []Phase, today string) *string {
	for _, p := range ph {
		if p.Key == PhaseConsolidate && p.StartsOn != nil && *p.StartsOn > today {
			return p.StartsOn
		}
	}
	return nil
}

// checkEarly: prima del consolidamento chiude solo chi amministra, e scrive perché.
func (x *Campaign) checkEarly(note string) error {
	switch {
	case x.ClosesFrom == nil:
		return nil
	case !x.CanCloseEarly:
		return engine.InvalidCode("validation.campagna.close_too_early", "status", "si chiude dal consolidamento in poi")
	case strings.TrimSpace(note) == "":
		return engine.InvalidCode("validation.campagna.early_reason", "note", "scrivi perché chiudi prima del consolidamento")
	}
	return nil
}

// leftOutReason è il motivo con cui una richiesta rimasta fuori cambia fase: quello scritto nella gara, se c'è. Dire «oltre
// il budget» di una richiesta a cui si è scelto di non dare niente sarebbe falso.
func (x *Campaign) leftOutReason(ctx context.Context, it CensusItem) string {
	switch {
	case !it.NotNow:
		return i18n.Tc(ctx, "demand.closing.over", i18n.P{"year": x.FiscalYear})
	case it.Note != "":
		return it.Note
	}
	return i18n.Tc(ctx, "demand.closing.not_now", i18n.P{"campaign": x.Title})
}

// ReopenInput: perché la campagna si riapre.
type ReopenInput struct {
	Reason string `json:"reason"`
}

// Reopen riapre una campagna chiusa, finché nessun budget deciso lì è andato in approvazione. Le bozze portate all'importo
// proposto tornano a quanto la richiesta chiedeva, così la proposta si può anche alzare; le richieste spostate alla chiusura
// restano dove sono.
func (c *Campaigns) Reopen(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ReopenInput) (*Campaign, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(in.Reason)
	switch {
	case x.Status != CampaignClosed:
		return nil, engine.InvalidCode("validation.campagna.not_closed", "status", "la campagna non è chiusa")
	case x.Approval.pending():
		return nil, engine.InvalidCode("validation.campagna.reopen_pending", "status", "la campagna aspetta una decisione: ritira prima quella richiesta")
	case x.Approval.approved():
		return nil, engine.InvalidCode("validation.campagna.reopen_approved", "status", "la campagna è già approvata: non si riapre")
	case x.BudgetsSent > 0:
		return nil, engine.InvalidCode("validation.campagna.reopen_sent", "status", "ci sono budget già andati in approvazione: la campagna non si riapre")
	case reason == "":
		return nil, engine.InvalidCode("validation.campagna.reopen_reason", "reason", "scrivi perché riapri la campagna")
	case len(reason) > 2000:
		return nil, engine.InvalidCode("validation.too_long", "reason", "il motivo è troppo lungo")
	}
	if err := c.unsettleRace(ctx, tx, actor, x); err != nil {
		return nil, err
	}
	if err := campaignsql.New(tx).ReopenCampaign(ctx, id); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "demand.campaign.reopen", id, campaignReopened{Reason: reason}); err != nil {
		return nil, err
	}
	return c.Get(ctx, tx, actor, id)
}

// Decision è ciò che una campagna chiusa ha deciso per una richiesta.
type Decision struct {
	CampaignID, Campaign string
	FundID               string // i soldi in gara erano di questo fondo; vuoto = tutto il budget dell'anno
	// Inside: la richiesta ha ottenuto AmountCents per l'anno e LaterCents per quelli dopo; altrimenti è rimasta fuori.
	Inside                              bool
	AmountCents, LaterCents, AskedCents int64
	Note                                string // che cosa resta fuori, o perché non ora
	// ApprovedNote: la campagna è stata approvata tutta insieme, da chi (ApprovedBy); vuoto se ogni richiesta si approva da sé.
	ApprovedNote, ApprovedBy string
	// Waits: la richiesta è dentro, e la campagna aspetta ancora la decisione sola per tutte.
	Waits bool
}

// DecidedFor legge la decisione della campagna chiusa dell'esercizio su una richiesta; nil se non ce n'è.
func DecidedFor(ctx context.Context, tx pgx.Tx, elementID, fiscalYearID string) (*Decision, error) {
	r, err := campaignsql.New(tx).DecidedInCampaign(ctx, campaignsql.DecidedInCampaignParams{ElementID: elementID, FiscalYearID: fiscalYearID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := &Decision{CampaignID: r.ID, Campaign: r.Title, FundID: r.FundID, Inside: r.Inside, AskedCents: r.AskedCents, Note: r.Note}
	if r.Inside {
		d.AmountCents, d.LaterCents, d.Waits = r.AmountCents, r.LaterCents, r.Waits
		if r.ApprovedAt != nil {
			d.ApprovedNote, d.ApprovedBy = approvedNote(ctx, r.Title, *r.ApprovedAt), r.ApprovedBy
		}
	} else if r.AmountCents > 0 {
		d.Note = "" // oltre il budget: la nota diceva che cosa togliere per farla entrare
	}
	return d, nil
}
