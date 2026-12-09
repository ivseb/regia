package demand

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/portfolio"
)

// Origine dell'importo di una richiesta nel censimento.
const (
	SourceApproved = "approved_budget" // il budget approvato dell'esercizio
	SourceEstimate = "estimate_high"   // la stima massima
	SourceNone     = "none"            // nessuna stima: conta zero
)

// campRequest è una richiesta della campagna, viva, con l'importo che conta nel censimento.
type campRequest struct {
	ID           string
	Key          string
	Title        string
	State        string
	Mandatory    bool
	Score        *float64
	EstimateHigh *int64
	Group        *string
	Subgroup     *string
	AmountCents  int64
	AmountSource string
}

// groupExpr: il valore testuale di un campo della richiesta ($n è la chiave; un campo con più valori dà il primo).
func groupExpr(n string) string {
	return `nullif(case when jsonb_typeof(e.fields -> ` + n + `) = 'array' then e.fields -> ` + n + ` ->> 0 else e.fields ->> ` + n + ` end, '')`
}

// requestsOf: le richieste vive della campagna (non unite, non chiuse né annullate, non cancellate), con
// l'importo del censimento: il budget approvato dell'esercizio se c'è, altrimenti la stima massima.
func (c *Campaigns) requestsOf(ctx context.Context, tx pgx.Tx, x *Campaign) ([]campRequest, error) {
	gf, sf := "", ""
	if x.GroupField != nil {
		gf = *x.GroupField
	}
	if x.SubgroupField != nil {
		sf = *x.SubgroupField
	}
	rows, err := tx.Query(ctx, `
		select e.id::text, coalesce(e.ref, ''), e.title, coalesce(o.name, ''), d.is_mandatory, d.score::float8, d.estimate_high_cents,
		       (select sum(l.amount_cents) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
		         where b.element_id = e.id and b.fiscal_year_id = $2 and b.status = 'approved' and b.kind <> 'forecast'),
		       `+groupExpr("$3::text")+`, `+groupExpr("$4::text")+`
		from ext_demand d
		join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and not e.is_draft
		  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where d.campaign_id = $1 and d.merged_into_element_id is null and coalesce(o.category, 'todo') in ('todo', 'in_progress')
		order by e.created_at, e.id`, x.ID, x.FiscalYearID, gf, sf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []campRequest
	for rows.Next() {
		var r campRequest
		var approved *int64
		if err := rows.Scan(&r.ID, &r.Key, &r.Title, &r.State, &r.Mandatory, &r.Score, &r.EstimateHigh, &approved, &r.Group, &r.Subgroup); err != nil {
			return nil, err
		}
		switch {
		case approved != nil && *approved > 0:
			r.AmountCents, r.AmountSource = *approved, SourceApproved
		case r.EstimateHigh != nil:
			r.AmountCents, r.AmountSource = *r.EstimateHigh, SourceEstimate
		default:
			r.AmountSource = SourceNone
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// labelsOf traduce i valori dei campi di raggruppamento (opzione, elemento o testo) nel nome da mostrare.
func labelsOf(ctx context.Context, tx pgx.Tx, values []string) (map[string]string, error) {
	out := map[string]string{}
	if len(values) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `select v, coalesce((select name from options where id::text = v),
			(select title from elements where id::text = v and deleted_at is null), v)
		from unnest($1::text[]) v`, values)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v, l string
		if err := rows.Scan(&v, &l); err != nil {
			return nil, err
		}
		out[v] = l
	}
	return out, rows.Err()
}

// CensusItem è una riga del censimento, nell'ordine della graduatoria.
type CensusItem struct {
	// Position: 0 se la richiesta non è in graduatoria (per esempio è ancora in Bozza): non conta nel plafond.
	Position        int      `json:"position"`
	ID              string   `json:"id"`
	Key             string   `json:"key"`
	Title           string   `json:"title"`
	State           string   `json:"state"`
	Group           *string  `json:"group"`
	GroupLabel      string   `json:"group_label"`
	Subgroup        *string  `json:"subgroup"`
	SubgroupLabel   string   `json:"subgroup_label"`
	Mandatory       bool     `json:"mandatory"`
	Score           *float64 `json:"score"`
	AmountCents     int64    `json:"amount_cents"`
	AmountSource    string   `json:"amount_source"`
	CumulativeCents int64    `json:"cumulative_cents"`
	// Inside: sta dentro la linea del plafond (senza plafond, tutte le richieste in graduatoria).
	Inside bool `json:"inside"`
	Ranked bool `json:"ranked"`
}

// SubTotal è il totale di un sottogruppo dentro un gruppo.
type SubTotal struct {
	Value       *string `json:"value"`
	Label       string  `json:"label"`
	Count       int     `json:"count"`
	AmountCents int64   `json:"amount_cents"`
}

// GroupTotal è il totale di un gruppo (per esempio un programma).
type GroupTotal struct {
	Value           *string    `json:"value"`
	Label           string     `json:"label"`
	Count           int        `json:"count"`
	AmountCents     int64      `json:"amount_cents"`
	InsideCount     int        `json:"inside_count"`
	OverCount       int        `json:"over_count"`
	WithoutEstimate int        `json:"without_estimate"`
	Subgroups       []SubTotal `json:"subgroups"`
}

// Census è il censimento della campagna fino alla capienza del plafond.
type Census struct {
	Campaign      *Campaign `json:"campaign"`
	EnvelopeCents *int64    `json:"envelope_cents"`
	// TotalCents: il totale delle richieste in graduatoria; InsideCents quello sotto la linea.
	TotalCents  int64 `json:"total_cents"`
	InsideCents int64 `json:"inside_cents"`
	OverCents   int64 `json:"over_cents"`
	// RemainingCents: quanto resta del plafond (può essere negativo se il solo obbligo lo supera); nil senza plafond.
	RemainingCents  *int64       `json:"remaining_cents"`
	InsideCount     int          `json:"inside_count"`
	OverCount       int          `json:"over_count"`
	WithoutEstimate int          `json:"without_estimate"`
	Unranked        int          `json:"unranked"`
	Items           []CensusItem `json:"items"`
	Groups          []GroupTotal `json:"groups"`
	Deadlines       []Deadline   `json:"deadlines"`
	// Overdue: le scadenze superate con richieste ancora incomplete, per gruppo.
	Overdue []Deadline `json:"overdue"`
}

// Census calcola il censimento: le richieste della campagna nell'ordine di RankingFor (graduatoria, obbligatorie
// prima), l'importo di ciascuna, il cumulato contro il plafond dell'esercizio e la linea.
func (c *Campaigns) Census(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Census, error) {
	x, err := c.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	return c.census(ctx, tx, actor, x, day(time.Now().UTC()))
}

func (c *Campaigns) census(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign, today string) (*Census, error) {
	reqs, err := c.requestsOf(ctx, tx, x)
	if err != nil {
		return nil, err
	}
	rk, err := c.rank.RankingFor(ctx, tx, actor, nil, portfolio.RankFilter{})
	if err != nil {
		return nil, err
	}
	pos := map[string]int{}
	for _, it := range rk.Items {
		pos[it.ID] = it.Position
	}
	sort.SliceStable(reqs, func(i, j int) bool {
		pi, pj := pos[reqs[i].ID], pos[reqs[j].ID]
		switch {
		case pi > 0 && pj > 0:
			return pi < pj
		case pi > 0 || pj > 0:
			return pi > 0
		}
		si, sj := -1.0, -1.0
		if reqs[i].Score != nil {
			si = *reqs[i].Score
		}
		if reqs[j].Score != nil {
			sj = *reqs[j].Score
		}
		if si != sj {
			return si > sj
		}
		return reqs[i].Key < reqs[j].Key
	})
	var vals []string
	seen := map[string]bool{}
	for _, r := range reqs {
		for _, v := range []*string{r.Group, r.Subgroup} {
			if v != nil && !seen[*v] {
				seen[*v] = true
				vals = append(vals, *v)
			}
		}
	}
	lab, err := labelsOf(ctx, tx, vals)
	if err != nil {
		return nil, err
	}
	label := func(v *string) string {
		if v == nil {
			return ""
		}
		return lab[*v]
	}
	out := &Census{Campaign: x, EnvelopeCents: x.EnvelopeCents, Items: []CensusItem{}, Groups: []GroupTotal{}}
	var cum int64
	over := false
	for _, r := range reqs {
		it := CensusItem{Position: pos[r.ID], ID: r.ID, Key: r.Key, Title: r.Title, State: r.State, Group: r.Group, GroupLabel: label(r.Group),
			Subgroup: r.Subgroup, SubgroupLabel: label(r.Subgroup), Mandatory: r.Mandatory, Score: r.Score,
			AmountCents: r.AmountCents, AmountSource: r.AmountSource, Ranked: pos[r.ID] > 0}
		if it.Ranked {
			cum += r.AmountCents
			if x.EnvelopeCents != nil && !over && cum > *x.EnvelopeCents {
				over = true
			}
			it.CumulativeCents, it.Inside = cum, !over
			out.TotalCents += r.AmountCents
			if it.Inside {
				out.InsideCents += r.AmountCents
				out.InsideCount++
			} else {
				out.OverCount++
			}
			if r.AmountSource == SourceNone {
				out.WithoutEstimate++
			}
		} else {
			out.Unranked++
		}
		out.Items = append(out.Items, it)
	}
	out.OverCents = out.TotalCents - out.InsideCents
	if x.EnvelopeCents != nil {
		rem := *x.EnvelopeCents - out.InsideCents
		out.RemainingCents = &rem
	}
	out.Groups = groupTotals(out.Items)
	if out.Deadlines, err = c.deadlines(ctx, tx, x, reqs, lab, today); err != nil {
		return nil, err
	}
	out.Overdue = []Deadline{}
	for _, d := range out.Deadlines {
		if d.Status == DeadlineLate {
			out.Overdue = append(out.Overdue, d)
		}
	}
	return out, nil
}

// groupKey porta il valore di un gruppo nella forma in cui le richieste lo conservano: per un campo a scelta
// l'id dell'opzione. Chi scrive il nome dell'opzione («Canali digitali»), da API o da un file, ottiene lo stesso
// gruppo del censimento invece di un gruppo che non combacia con nessuna richiesta.
func groupKey(ctx context.Context, tx pgx.Tx, field *string, v *string) (*string, error) {
	if field == nil || v == nil {
		return v, nil
	}
	var id string
	err := tx.QueryRow(ctx, `select o.id::text from field_defs f join options o on o.tenant_id = f.tenant_id and o.option_set_id = f.option_set_id
		where f.key = $1 and (o.id::text = $2 or lower(o.name) = lower($2)) order by (o.id::text = $2) desc, o.archived limit 1`, *field, *v).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, nil // campo libero o valore non tra le opzioni: resta com'è
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func sameVal(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// groupTotals somma per gruppo e, dentro il gruppo, per sottogruppo: conta tutte le richieste vive della campagna;
// dentro e oltre il plafond solo quelle in graduatoria.
func groupTotals(items []CensusItem) []GroupTotal {
	out := []GroupTotal{}
	idx := map[string]int{}
	key := func(v *string) string {
		if v == nil {
			return "\x00"
		}
		return *v
	}
	for _, it := range items {
		gi, ok := idx[key(it.Group)]
		if !ok {
			gi = len(out)
			idx[key(it.Group)] = gi
			out = append(out, GroupTotal{Value: it.Group, Label: it.GroupLabel, Subgroups: []SubTotal{}})
		}
		g := &out[gi]
		g.Count++
		g.AmountCents += it.AmountCents
		if it.Ranked && it.Inside {
			g.InsideCount++
		} else if it.Ranked {
			g.OverCount++
		}
		if it.AmountSource == SourceNone {
			g.WithoutEstimate++
		}
		if it.Subgroup != nil {
			found := false
			for i := range g.Subgroups {
				if sameVal(g.Subgroups[i].Value, it.Subgroup) {
					g.Subgroups[i].Count++
					g.Subgroups[i].AmountCents += it.AmountCents
					found = true
					break
				}
			}
			if !found {
				g.Subgroups = append(g.Subgroups, SubTotal{Value: it.Subgroup, Label: it.SubgroupLabel, Count: 1, AmountCents: it.AmountCents})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Value == nil) != (out[j].Value == nil) {
			return out[i].Value != nil
		}
		return out[i].Label < out[j].Label
	})
	return out
}
