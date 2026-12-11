package demand

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	AmountCents   int64    `json:"amount_cents"`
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
	res := &CloseResult{Baseline: b, Moved: []string{}, Skipped: []string{}}
	if to := strings.TrimSpace(in.MoveOverTo); to != "" {
		reason := fmt.Sprintf("Oltre il plafond della campagna %s", x.FiscalYear)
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
	if _, err := tx.Exec(ctx, `update demand_campaigns set status = 'closed', closed_at = now(), closed_by = $2::uuid, baseline_id = $3, updated_at = now() where id = $1`,
		id, nullableID(actor.MemberID), b.ID); err != nil {
		return nil, err
	}
	payload := map[string]any{"baseline_id": b.ID, "requests": b.Items, "inside": b.InsideItems, "total_cents": b.TotalCents,
		"moved": len(res.Moved), "skipped": len(res.Skipped)}
	if early {
		payload["early"] = true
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
	var id string
	if err := tx.QueryRow(ctx, `insert into portfolio_baselines (tenant_id, campaign_id, fiscal_year_id, taken_by, envelope_cents, total_cents, inside_cents, note)
		values (app_tenant(), $1, $2, $3::uuid, $4, $5, $6, $7) returning id::text`,
		x.ID, x.FiscalYearID, nullableID(actor.MemberID), x.EnvelopeCents, cen.TotalCents, cen.InsideCents, strings.TrimSpace(note)).Scan(&id); err != nil {
		return nil, err
	}
	for _, it := range cen.Items {
		if !it.Ranked {
			continue
		}
		if _, err := tx.Exec(ctx, `insert into portfolio_baseline_items (tenant_id, baseline_id, element_id, rank, ref, title, group_value, subgroup_value, score,
				amount_cents, amount_source, inside, state)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			id, it.ID, it.Position, it.Key, it.Title, it.Group, it.Subgroup, it.Score, it.AmountCents, it.AmountSource, it.Inside, it.State); err != nil {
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
		if _, err := tx.Exec(ctx, `update demand_campaigns set baseline_id = $2, updated_at = now() where id = $1`, id, b.ID); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, actor, "demand.campaign.baseline", id, map[string]any{"baseline_id": b.ID, "requests": b.Items, "total_cents": b.TotalCents}); err != nil {
		return nil, err
	}
	return b, nil
}

const baselineSelect = `select b.id::text, b.campaign_id::text, b.fiscal_year_id::text, b.taken_at, coalesce(m.display_name, ''), b.envelope_cents,
	b.total_cents, b.inside_cents, b.note,
	(select count(*) from portfolio_baseline_items i where i.baseline_id = b.id),
	(select count(*) from portfolio_baseline_items i where i.baseline_id = b.id and i.inside)
	from portfolio_baselines b left join members m on m.tenant_id = b.tenant_id and m.id = b.taken_by`

func (c *Campaigns) baseline(ctx context.Context, tx pgx.Tx, id string, rows bool) (*Baseline, error) {
	var b Baseline
	err := tx.QueryRow(ctx, baselineSelect+` where b.id = $1`, id).Scan(&b.ID, &b.CampaignID, &b.FiscalYearID, &b.TakenAt, &b.TakenBy, &b.EnvelopeCents,
		&b.TotalCents, &b.InsideCents, &b.Note, &b.Items, &b.InsideItems)
	if err != nil {
		return nil, err
	}
	if !rows {
		return &b, nil
	}
	rs, err := tx.Query(ctx, `select i.element_id::text, not coalesce(`+engine.ConfOK("e")+`, true), i.rank,
			case when `+engine.ConfOK("e")+` is false then '' else i.ref end, case when `+engine.ConfOK("e")+` is false then '' else i.title end, i.group_value, i.subgroup_value, i.score::float8, i.amount_cents, i.amount_source, i.inside, i.state,
			coalesce((select name from options where id::text = i.group_value), (select title from elements where id::text = i.group_value), i.group_value, ''),
			coalesce((select name from options where id::text = i.subgroup_value), (select title from elements where id::text = i.subgroup_value), i.subgroup_value, '')
		from portfolio_baseline_items i left join elements e on e.tenant_id = i.tenant_id and e.id = i.element_id
		where i.baseline_id = $1 order by i.rank`, id)
	if err != nil {
		return nil, err
	}
	b.Rows, err = pgx.CollectRows(rs, func(r pgx.CollectableRow) (BaselineRow, error) {
		var x BaselineRow
		err := r.Scan(&x.ElementID, &x.Restricted, &x.Rank, &x.Key, &x.Title, &x.Group, &x.Subgroup, &x.Score, &x.AmountCents, &x.AmountSource, &x.Inside, &x.State, &x.GroupLabel, &x.SubgroupLabel)
		return x, err
	})
	if b.Rows == nil {
		b.Rows = []BaselineRow{}
	}
	return &b, err
}

// Baselines elenca le fotografie della campagna, dalla più recente.
func (c *Campaigns) Baselines(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) ([]Baseline, error) {
	if _, err := c.Get(ctx, tx, actor, id); err != nil {
		return nil, err
	}
	rs, err := tx.Query(ctx, baselineSelect+` where b.campaign_id = $1 order by b.taken_at desc, b.id`, id)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rs, func(r pgx.CollectableRow) (Baseline, error) {
		var b Baseline
		err := r.Scan(&b.ID, &b.CampaignID, &b.FiscalYearID, &b.TakenAt, &b.TakenBy, &b.EnvelopeCents, &b.TotalCents, &b.InsideCents, &b.Note, &b.Items, &b.InsideItems)
		return b, err
	})
	if out == nil {
		out = []Baseline{}
	}
	return out, err
}

// BaselineDetail è una fotografia con le sue righe, in sola lettura.
func (c *Campaigns) BaselineDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, baselineID string) (*Baseline, error) {
	if _, err := c.Get(ctx, tx, actor, id); err != nil {
		return nil, err
	}
	if !uuidShaped(baselineID) {
		return nil, engine.ErrNotFound
	}
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from portfolio_baselines where id = $1 and campaign_id = $2)`, baselineID, id).Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrNotFound
	}
	return c.baseline(ctx, tx, baselineID, true)
}
