package demand

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/modules/portfolio"
)

// FollowRanking porta nella graduatoria l'esito della campagna aperta o chiusa, se ce n'è una. I posti che decidono chi entra
// sono quelli di tutto il portafoglio: con una graduatoria ristretta a un'area si rileggono interi.
func (c *Campaigns) FollowRanking(ctx context.Context, tx pgx.Tx, actor engine.Actor, rk *portfolio.Ranking) error {
	id, err := campaignsql.New(tx).PortfolioCampaign(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	reqs, err := requestsOf(ctx, tx, x)
	if err != nil {
		return err
	}
	full := rk
	if rk.Scope != nil {
		if full, err = c.rank.RankingFor(ctx, tx, actor, nil, portfolio.RankFilter{}); err != nil {
			return err
		}
	}
	pos := map[string]int{}
	for _, it := range full.Items {
		pos[it.ID] = it.Position
	}
	sortByRank(reqs, pos)
	cen := &Census{}
	fillCensusItems(cen, x, reqs, pos, func(*string) string { return "" })
	if err := c.asDecided(ctx, tx, x, cen); err != nil {
		return err
	}
	out := &portfolio.Campaign{ID: x.ID, Title: x.Title, FiscalYear: x.FiscalYear, Status: x.Status, Fund: x.Fund, EnvelopeCents: x.EnvelopeCents,
		InsideCents: cen.InsideCents, InsideCount: cen.InsideCount, OverCount: cen.OverCount, NotNowCount: cen.NotNowCount,
		Waits: x.Approval.pending(), Approved: x.Approval.approved()}
	if x.EnvelopeCents != nil {
		rem := *x.EnvelopeCents - cen.InsideCents
		out.RemainingCents = &rem
	}
	races := make(map[string]*portfolio.Race, len(cen.Items))
	for _, it := range cen.Items {
		races[it.ID] = it.race()
	}
	rk.FollowCampaign(out, races)
	return nil
}

// asDecided: a campagna chiusa vale la fotografia della chiusura. Rifare i conti direbbe altro, perché le bozze dei budget sono
// già state portate all'importo deciso e sembrerebbe che la richiesta chiedesse proprio quello.
func (c *Campaigns) asDecided(ctx context.Context, tx pgx.Tx, x *Campaign, cen *Census) error {
	if x.Status != CampaignClosed {
		return nil
	}
	id, err := campaignsql.New(tx).ClosingBaseline(ctx, x.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err := c.baseline(ctx, tx, id, true)
	if err != nil {
		return err
	}
	was := make(map[string]BaselineRow, len(b.Rows))
	cen.InsideCents, cen.InsideCount, cen.OverCount, cen.NotNowCount = b.InsideCents, b.InsideItems, 0, 0
	for _, r := range b.Rows {
		was[r.ElementID] = r
		switch {
		case r.Inside:
		case r.AmountCents == 0 && r.AskedCents > 0:
			cen.NotNowCount++
		default:
			cen.OverCount++
		}
	}
	kept := cen.Items[:0]
	for _, it := range cen.Items {
		r, ok := was[it.ID]
		if it.PaidBy == "" && !ok {
			continue
		}
		if it.PaidBy == "" {
			it.AskedCents, it.AmountCents, it.LaterCents, it.Note = r.AskedCents, r.AmountCents, r.LaterCents, r.Note
			it.Inside, it.NotNow = r.Inside, r.AmountCents == 0 && r.AskedCents > 0
		}
		kept = append(kept, it)
	}
	cen.Items = kept
	return nil
}

func (it CensusItem) race() *portfolio.Race {
	return &portfolio.Race{Inside: it.Inside, NotNow: it.NotNow, AskedCents: it.AskedCents, AmountCents: it.AmountCents, LaterCents: it.LaterCents,
		PaidBy: it.PaidBy, Note: it.Note}
}

// tellOutcome dice a chi ha chiesto e allo sponsor com'è andata, alla chiusura e non prima: fino ad allora gli importi sono
// proposte che cambiano. Chi la richiesta la paga da sé, o non era in gara, non ha niente da sapere.
// Se riceve meno di quanto chiesto lo sa anche chi ne ha verificato la stima. Con waits qualcuno deve ancora approvare la
// campagna, e l'avviso lo dice.
func (c *Campaigns) tellOutcome(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign, cen *Census, waits bool) error {
	for _, it := range cen.Items {
		if !it.Ranked {
			continue
		}
		who, err := campaignsql.New(tx).RequestPeople(ctx, it.ID)
		if err != nil {
			return err
		}
		notice := notify.Notice{Kind: notify.KindProject, ElementID: it.ID, ActorID: actor.MemberID, Members: who}
		told := x.outcome(it)
		told.Waits = waits && it.Inside
		if _, err := notify.EmitPayload(ctx, tx, notice, told); err != nil {
			return err
		}
		// Chi ha verificato la stima può dire che non basta prima che qualcuno firmi il budget.
		if it.verifier == "" || !it.Inside || it.Decided || it.AmountCents >= it.AskedCents {
			continue
		}
		short := x.outcome(it)
		short.Event, notice.Members = notify.CampaignShort, []string{it.verifier}
		if _, err := notify.EmitPayload(ctx, tx, notice, short); err != nil {
			return err
		}
	}
	return nil
}

// OutcomeFor legge che cosa ha deciso per una richiesta la campagna chiusa in cui era; nil se non c'è.
func OutcomeFor(ctx context.Context, tx pgx.Tx, elementID string) (*Decision, error) {
	year, err := campaignsql.New(tx).CampaignYearOf(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return DecidedFor(ctx, tx, elementID, year)
}
