package demand

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/platform/sqlval"
)

// Baseline è la fotografia del censimento di una campagna: immutabile. Una nuova fotografia è una testata nuova,
// la vecchia resta.
type Baseline struct {
	ID            string    `json:"id"`
	CampaignID    string    `json:"campaign_id"`
	FiscalYearID  string    `json:"fiscal_year_id"`
	TakenAt       time.Time `json:"taken_at"`
	TakenBy       string    `json:"taken_by"`
	EnvelopeCents *int64    `json:"envelope_cents"`
	TotalCents    int64     `json:"total_cents"`
	InsideCents   int64     `json:"inside_cents"`
	Note          string    `json:"note"`
	Items         int       `json:"items"`
	InsideItems   int       `json:"inside_items"`
	// Rows c'è solo nel dettaglio.
	Rows []BaselineRow `json:"rows,omitempty"`
}

// BaselineRow è una richiesta come stava al momento della fotografia.
type BaselineRow struct {
	ElementID string `json:"element_id"`
	// Restricted: la richiesta è riservata per chi guarda; conta nei totali ma non si nomina.
	Restricted    bool     `json:"restricted,omitempty"`
	Rank          int      `json:"rank"`
	Key           string   `json:"key"`
	Title         string   `json:"title"`
	Group         *string  `json:"group_value"`
	GroupLabel    string   `json:"group_label"`
	Subgroup      *string  `json:"subgroup_value"`
	SubgroupLabel string   `json:"subgroup_label"`
	Score         *float64 `json:"score"`
	AskedCents    int64    `json:"asked_cents"`
	AmountCents   int64    `json:"amount_cents"`
	LaterCents    int64    `json:"later_cents"`
	Note          string   `json:"note"`
	AmountSource  string   `json:"amount_source"`
	Inside        bool     `json:"inside"`
	State         string   `json:"state"`
}

// CloseInput: la chiusura può spostare le richieste oltre il plafond in una fase scelta.
type CloseInput struct {
	Note string `json:"note"`
	// MoveOverTo: la fase in cui passano le richieste oltre il plafond; vuoto = restano dove sono. Si sposta solo
	// dove il processo ha un passaggio valido verso quella fase.
	MoveOverTo string `json:"move_over_to"`
}

// CloseResult è l'esito della chiusura.
type CloseResult struct {
	Campaign *Campaign `json:"campaign"`
	Baseline *Baseline `json:"baseline"`
	// Moved e Skipped: le richieste oltre il plafond spostate e quelle senza un passaggio valido.
	Moved   []string `json:"moved"`
	Skipped []string `json:"skipped"`
}

// Close chiude la campagna scrivendo la baseline. Si può dal consolidamento in poi (chi amministra anche prima).
// Non sposta le richieste, salvo la scelta «le richieste oltre il plafond passano a».
func (c *Campaigns) Close(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CloseInput) (*CloseResult, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	switch x.Status {
	case CampaignDraft:
		return nil, engine.InvalidCode("validation.campagna.not_open", "status", "la campagna non è ancora aperta")
	case CampaignClosed:
		return nil, engine.InvalidCode("validation.campagna.closed", "status", "la campagna è già chiusa")
	}
	early := !phaseReached(x.Phases, PhaseConsolidate, day(time.Now().UTC()))
	if early && !actor.Has("tenant.admin") {
		return nil, engine.InvalidCode("validation.campagna.close_too_early", "status", "si chiude dal consolidamento in poi")
	}
	cen, err := c.census(ctx, tx, actor, x, day(time.Now().UTC()))
	if err != nil {
		return nil, err
	}
	b, err := c.writeBaseline(ctx, tx, actor, x, cen, in.Note)
	if err != nil {
		return nil, err
	}
	if err := c.settleRace(ctx, tx, actor, x, cen); err != nil {
		return nil, err
	}
	res := &CloseResult{Baseline: b, Moved: []string{}, Skipped: []string{}}
	if to := strings.TrimSpace(in.MoveOverTo); to != "" {
		reason := fmt.Sprintf("Oltre il budget della campagna %s", x.FiscalYear)
		for _, it := range cen.Items {
			if !it.Ranked || it.Inside {
				continue
			}
			if c.moveTo(ctx, tx, actor, it.ID, to, reason) {
				res.Moved = append(res.Moved, it.Key)
			} else {
				res.Skipped = append(res.Skipped, it.Key)
			}
		}
	}
	if err := campaignsql.New(tx).CloseCampaign(ctx, campaignsql.CloseCampaignParams{
		ID: id, ClosedBy: sqlval.OptionalString(actor.MemberID), BaselineID: b.ID,
	}); err != nil {
		return nil, err
	}
	payload := campaignClosed{
		campaignBaseline: b.auditData(), Inside: b.InsideItems,
		Moved: len(res.Moved), Skipped: len(res.Skipped), Early: early,
	}
	if err := audited(ctx, tx, actor, "demand.campaign.close", id, payload); err != nil {
		return nil, err
	}
	if res.Campaign, err = c.Get(ctx, tx, actor, id); err != nil {
		return nil, err
	}
	return res, nil
}

// phaseReached: oggi è nella fase indicata o dopo (senza date, la fase conta come raggiunta).
func phaseReached(ph []Phase, key, today string) bool {
	for _, p := range ph {
		if p.Key == key {
			return p.StartsOn == nil || *p.StartsOn <= today
		}
	}
	return true
}

// moveTo porta la richiesta in una fase se il processo ha un passaggio valido; in un punto di salvataggio, così un
// passaggio rifiutato (controlli del processo) non rovina la chiusura.
func (c *Campaigns) moveTo(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, to, reason string) bool {
	el, err := c.eng.Get(ctx, tx, actor, elementID)
	if err != nil {
		return false
	}
	trs, err := c.eng.Available(ctx, tx, actor, el)
	if err != nil {
		return false
	}
	ok := false
	for _, t := range trs {
		if t.To == to {
			ok = true
		}
	}
	if !ok {
		return false
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false
	}
	if _, err := c.eng.Transition(ctx, sp, actor, el.ID, to, reason, engine.TransitionOpts{}); err != nil {
		_ = sp.Rollback(ctx)
		return false
	}
	return sp.Commit(ctx) == nil
}

func (c *Campaigns) writeBaseline(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign, cen *Census, note string) (*Baseline, error) {
	if len(note) > 2000 {
		return nil, engine.InvalidCode("validation.too_long", "note", "la nota è troppo lunga")
	}
	q := campaignsql.New(tx)
	id, err := q.CreateBaseline(ctx, campaignsql.CreateBaselineParams{
		CampaignID: x.ID, FiscalYearID: x.FiscalYearID, TakenBy: sqlval.OptionalString(actor.MemberID),
		EnvelopeCents: x.EnvelopeCents, TotalCents: cen.TotalCents, InsideCents: cen.InsideCents, Note: strings.TrimSpace(note),
	})
	if err != nil {
		return nil, err
	}
	for _, it := range cen.Items {
		if !it.Ranked {
			continue
		}
		if err := q.AddBaselineItem(ctx, campaignsql.AddBaselineItemParams{
			BaselineID: id, ElementID: it.ID, Rank: int32(it.Position), Ref: it.Key, Title: it.Title,
			GroupValue: it.Group, SubgroupValue: it.Subgroup, Score: it.Score, AmountCents: it.AmountCents,
			AmountSource: it.AmountSource, Inside: it.Inside, State: it.State, AskedCents: &it.AskedCents, LaterCents: it.LaterCents, Note: it.Note,
		}); err != nil {
			return nil, err
		}
	}
	return c.baseline(ctx, tx, id, false)
}

// TakeBaseline scrive una baseline nuova (la campagna è aperta o chiusa); le precedenti non cambiano.
func (c *Campaigns) TakeBaseline(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, note string) (*Baseline, error) {
	if err := c.requireManage(actor); err != nil {
		return nil, err
	}
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if x.Status == CampaignDraft {
		return nil, engine.InvalidCode("validation.campagna.not_open", "status", "la campagna non è ancora aperta")
	}
	cen, err := c.census(ctx, tx, actor, x, day(time.Now().UTC()))
	if err != nil {
		return nil, err
	}
	b, err := c.writeBaseline(ctx, tx, actor, x, cen, note)
	if err != nil {
		return nil, err
	}
	if x.Status == CampaignClosed {
		if err := campaignsql.New(tx).SetBaseline(ctx, campaignsql.SetBaselineParams{ID: id, BaselineID: b.ID}); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, actor, "demand.campaign.baseline", id, b.auditData()); err != nil {
		return nil, err
	}
	return b, nil
}

func baselineFromRow(r campaignsql.GetBaselineRow) Baseline {
	return Baseline{
		ID: r.ID, CampaignID: r.CampaignID, FiscalYearID: r.FiscalYearID, TakenAt: r.TakenAt, TakenBy: r.TakenBy,
		EnvelopeCents: r.EnvelopeCents, TotalCents: r.TotalCents, InsideCents: r.InsideCents, Note: r.Note,
		Items: int(r.Items), InsideItems: int(r.InsideItems),
	}
}

func (c *Campaigns) baseline(ctx context.Context, tx pgx.Tx, id string, rows bool) (*Baseline, error) {
	q := campaignsql.New(tx)
	row, err := q.GetBaseline(ctx, id)
	if err != nil {
		return nil, err
	}
	b := baselineFromRow(row)
	if !rows {
		return &b, nil
	}
	items, err := q.ListBaselineItems(ctx, id)
	if err != nil {
		return nil, err
	}
	b.Rows = make([]BaselineRow, len(items))
	for i, r := range items {
		b.Rows[i] = BaselineRow{
			ElementID: r.ElementID, Restricted: r.Restricted, Rank: int(r.Rank), Key: r.Ref, Title: r.Title,
			Group: r.GroupValue, Subgroup: r.SubgroupValue, Score: r.Score, AmountCents: r.AmountCents,
			AmountSource: r.AmountSource, Inside: r.Inside, State: r.State, AskedCents: r.AskedCents, LaterCents: r.LaterCents, Note: r.Note, GroupLabel: r.GroupLabel, SubgroupLabel: r.SubgroupLabel,
		}
	}
	return &b, nil
}

// Baselines elenca le fotografie della campagna, dalla più recente.
func (c *Campaigns) Baselines(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) ([]Baseline, error) {
	if _, err := c.Get(ctx, tx, actor, id); err != nil {
		return nil, err
	}
	rows, err := campaignsql.New(tx).ListBaselines(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Baseline, len(rows))
	for i, r := range rows {
		out[i] = baselineFromRow(campaignsql.GetBaselineRow(r))
	}
	return out, nil
}

// BaselineDetail è una fotografia con le sue righe, in sola lettura.
func (c *Campaigns) BaselineDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, baselineID string) (*Baseline, error) {
	if _, err := c.Get(ctx, tx, actor, id); err != nil {
		return nil, err
	}
	if !uuidShaped(baselineID) {
		return nil, engine.ErrNotFound
	}
	ok, err := campaignsql.New(tx).HasBaseline(ctx, campaignsql.HasBaselineParams{ID: baselineID, CampaignID: id})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrNotFound
	}
	return c.baseline(ctx, tx, baselineID, true)
}
