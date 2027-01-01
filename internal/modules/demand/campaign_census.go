package demand

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/sqlval"
)

// Origine dell'importo di una richiesta nel censimento.
const (
	SourceApproved = "approved_budget" // il budget approvato dell'esercizio
	SourceWritten  = "written_budget"  // il budget scritto nella richiesta e non ancora approvato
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
	Estimate     EstimateBasis
	Group        *string
	Subgroup     *string
	AmountSource string
	// AskedCents è quanto chiede per l'anno, LaterAsked per gli anni dopo; AmountCents e LaterCents quanto si propone di dare.
	AskedCents, LaterAsked  int64
	AmountCents, LaterCents int64
	Proposal                string // perché si propone meno
	Decided                 bool   // il budget è già approvato: la proposta non conta più
	Draft                   bool   // il budget è ancora in bozza: alla chiusura prende l'importo proposto
	// PaidBy: la richiesta non è in gara, perché la paga quest'area (o un altro fondo).
	PaidBy string
}

// requestsOf: le richieste vive della campagna (non unite, non chiuse né annullate, non cancellate), con
// l'importo del censimento: il budget dell'esercizio se è scritto, altrimenti la stima massima.
func requestsOf(ctx context.Context, tx pgx.Tx, x *Campaign) ([]campRequest, error) {
	rows, err := campaignsql.New(tx).ListCampaignRequests(ctx, campaignsql.ListCampaignRequestsParams{
		CampaignID: x.ID, FiscalYearID: x.FiscalYearID, GroupField: sqlval.Deref(x.GroupField), SubgroupField: sqlval.Deref(x.SubgroupField),
	})
	if err != nil {
		return nil, err
	}
	rc, err := raceOf(ctx, tx, x)
	if err != nil {
		return nil, err
	}
	verified, err := verifiesEstimates(ctx, tx)
	if err != nil {
		return nil, err
	}
	var out []campRequest
	for _, row := range rows {
		r := campRequest{ID: row.ID, Key: row.Ref, Title: row.Title, State: row.State, Mandatory: row.IsMandatory,
			Score: row.Score, Group: row.GroupValue, Subgroup: row.SubgroupValue,
			Estimate: EstimateBasis{LowCents: row.EstimateLowCents, HighCents: row.EstimateHighCents},
		}
		r.Estimate.check(verified, row.Verified, row.VerifierID, row.VerifiedBy)
		switch {
		case row.Approved > 0:
			r.AskedCents, r.AmountSource, r.Decided = row.Approved, SourceApproved, true
		case row.BudgetCents > 0:
			r.AskedCents, r.AmountSource, r.Draft = row.BudgetCents, SourceWritten, row.BudgetStatus == "draft"
		case row.EstimateHighCents != nil:
			r.AskedCents, r.AmountSource = *row.EstimateHighCents, SourceEstimate
		default:
			r.AmountSource = SourceNone
		}
		r.LaterAsked = row.LaterCents
		rc.enter(&r, row)
		out = append(out, r)
	}
	return out, nil
}

// labelsOf traduce i valori dei campi di raggruppamento (opzione, elemento o testo) nel nome da mostrare.
func labelsOf(ctx context.Context, tx pgx.Tx, values []string) (map[string]string, error) {
	out := map[string]string{}
	if len(values) == 0 {
		return out, nil
	}
	rows, err := campaignsql.New(tx).GroupLabels(ctx, values)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.Value] = r.Label
	}
	return out, nil
}

// CensusItem è una riga del censimento, nell'ordine della graduatoria.
type CensusItem struct {
	// Position: il posto fra le richieste in gara, da 1; 0 per chi non lo è (ancora in Bozza, o pagata da altri).
	Position      int      `json:"position"`
	ID            string   `json:"id"`
	Key           string   `json:"key"`
	Title         string   `json:"title"`
	State         string   `json:"state"`
	Group         *string  `json:"group"`
	GroupLabel    string   `json:"group_label"`
	Subgroup      *string  `json:"subgroup"`
	SubgroupLabel string   `json:"subgroup_label"`
	Mandatory     bool     `json:"mandatory"`
	Score         *float64 `json:"score"`
	// AskedCents: quanto chiede per l'anno; AmountCents: quanto si propone di dare, ed è ciò che conta nel cumulato.
	AskedCents      int64  `json:"asked_cents"`
	AmountCents     int64  `json:"amount_cents"`
	LaterAsked      int64  `json:"later_asked_cents"`
	LaterCents      int64  `json:"later_cents"`
	Note            string `json:"note"`
	Decided         bool   `json:"decided"`
	PaidBy          string `json:"paid_by"`
	AmountSource    string `json:"amount_source"`
	CumulativeCents int64  `json:"cumulative_cents"`
	// Inside: sta dentro la linea del plafond (senza plafond, tutte le richieste in graduatoria).
	Inside bool `json:"inside"`
	// Ranked: è in gara. Una richiesta pagata da altri (PaidBy) o fuori dalla graduatoria non lo è.
	Ranked bool `json:"ranked"`
	// NotNow: si propone di non darle niente adesso.
	NotNow bool `json:"not_now"`
	EstimateBasis
	// BelowMin: si propone qualcosa, ma meno della stima minima. Può essere giusto, se il lavoro è stato ridotto.
	BelowMin bool `json:"below_min"`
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
	AskedCents  int64 `json:"asked_cents"` // quanto chiedono tutte, prima delle proposte
	InsideCents int64 `json:"inside_cents"`
	OverCents   int64 `json:"over_cents"`
	// RemainingCents: quanto resta del plafond (può essere negativo se il solo obbligo lo supera); nil senza plafond.
	RemainingCents  *int64       `json:"remaining_cents"`
	InsideCount     int          `json:"inside_count"`
	OverCount       int          `json:"over_count"`
	NotNowCount     int          `json:"not_now_count"`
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

// sortByRank ordina le richieste: prima quelle in graduatoria (per posizione), poi per punteggio decrescente e per chiave.
func sortByRank(reqs []campRequest, pos map[string]int) {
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
}

// groupLabels dà le etichette dei gruppi e sottogruppi usati dalle richieste, letti una volta sola.
func groupLabels(ctx context.Context, tx pgx.Tx, reqs []campRequest) (map[string]string, error) {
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
	return labelsOf(ctx, tx, vals)
}

// fillCensusItems costruisce le righe del censimento con il cumulato rispetto al plafond della campagna e i totali: dentro, oltre, senza stima, fuori graduatoria.
func fillCensusItems(out *Census, x *Campaign, reqs []campRequest, pos map[string]int, label func(*string) string) {
	var cum int64
	over, place := false, 0
	for _, r := range reqs {
		it := CensusItem{ID: r.ID, Key: r.Key, Title: r.Title, State: r.State, Group: r.Group, GroupLabel: label(r.Group),
			Subgroup: r.Subgroup, SubgroupLabel: label(r.Subgroup), Mandatory: r.Mandatory, Score: r.Score,
			AmountCents: r.AmountCents, AmountSource: r.AmountSource, AskedCents: r.AskedCents, LaterAsked: r.LaterAsked, LaterCents: r.LaterCents, Note: r.Proposal,
			Decided: r.Decided, PaidBy: r.PaidBy, Ranked: pos[r.ID] > 0 && r.PaidBy == "",
			EstimateBasis: r.Estimate, BelowMin: r.Estimate.Below(r.AmountCents + r.LaterCents)}
		if it.Ranked {
			// Il posto nel portafoglio conta anche chi non è in questa gara: qui lascerebbe dei buchi.
			place++
			it.Position = place
			cum += r.AmountCents
			it.NotNow = r.AmountCents == 0 && r.AskedCents > 0
			out.AskedCents += r.AskedCents
			if x.EnvelopeCents != nil && !over && cum > *x.EnvelopeCents {
				over = true
			}
			it.CumulativeCents, it.Inside = cum, !over && !it.NotNow
			out.TotalCents += r.AmountCents
			if it.NotNow {
				out.NotNowCount++
			} else if it.Inside {
				out.InsideCents += r.AmountCents
				out.InsideCount++
			} else {
				out.OverCount++
			}
			if r.AmountSource == SourceNone {
				out.WithoutEstimate++
			}
		} else if r.PaidBy == "" {
			out.Unranked++
		}
		out.Items = append(out.Items, it)
	}
}

func (c *Campaigns) census(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *Campaign, today string) (*Census, error) {
	reqs, err := requestsOf(ctx, tx, x)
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
	sortByRank(reqs, pos)
	lab, err := groupLabels(ctx, tx, reqs)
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
	fillCensusItems(out, x, reqs, pos, label)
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
	id, err := campaignsql.New(tx).GroupOption(ctx, campaignsql.GroupOptionParams{FieldKey: *field, Value: *v})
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
