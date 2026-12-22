package portfolio

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/portfolio/internal/portfoliosql"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Settings sono le impostazioni della graduatoria del tenant.
type Settings struct {
	MandatoryFirst bool       `json:"mandatory_first"` // obblighi normativi in testa
	BudgetCents    *int64     `json:"budget_cents"`    // budget disponibile: traccia la linea di taglio
	EstimateBasis  string     `json:"estimate_basis"`  // low | mid | high: quale stima si somma
	ExcludedPhases []string   `json:"excluded_phases"` // fasi aperte che non entrano in graduatoria
	RankRoles      []string   `json:"rank_roles"`      // ruoli sulla richiesta che possono forzare l'ordine
	UpdatedAt      *time.Time `json:"updated_at"`
	UpdatedBy      *string    `json:"updated_by"`
}

// defaultSettings: la graduatoria esclude per impostazione predefinita la fase con significato «bozza».
func defaultSettings(ctx context.Context, tx pgx.Tx) Settings {
	return Settings{MandatoryFirst: true, EstimateBasis: "high", RankRoles: []string{"pmo"},
		ExcludedPhases: []string{engine.PhaseNameByMeaning(ctx, tx, "business_request", engine.MeaningDraft, "Bozza")}}
}

// GetSettings legge le impostazioni (i default se il tenant non le ha ancora salvate).
func GetSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	st := defaultSettings(ctx, tx)
	r, err := portfoliosql.New(tx).PortfolioSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultSettings(ctx, tx), nil
	}
	if err != nil {
		return st, err
	}
	st.MandatoryFirst, st.BudgetCents, st.EstimateBasis = r.MandatoryFirst, r.BudgetCents, r.EstimateBasis
	st.ExcludedPhases, st.RankRoles, st.UpdatedAt, st.UpdatedBy = r.ExcludedPhases, r.RankRoles, &r.UpdatedAt, r.DisplayName
	return st, nil
}

// SettingsInput modifica le impostazioni; i campi assenti restano come sono.
type SettingsInput struct {
	MandatoryFirst *bool     `json:"mandatory_first"`
	BudgetCents    *int64    `json:"budget_cents"`
	ClearBudget    bool      `json:"clear_budget"`
	EstimateBasis  *string   `json:"estimate_basis"`
	ExcludedPhases *[]string `json:"excluded_phases"`
	RankRoles      *[]string `json:"rank_roles"`
}

// UpdateSettings salva le impostazioni della graduatoria (permesso portfolio.admin).
func (s *Service) UpdateSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SettingsInput) (Settings, error) {
	if err := requireAdmin(actor); err != nil {
		return Settings{}, err
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return st, err
	}
	if in.MandatoryFirst != nil {
		st.MandatoryFirst = *in.MandatoryFirst
	}
	if in.BudgetCents != nil {
		if *in.BudgetCents < 0 {
			return st, engine.InvalidCode("validation.not_negative", "budget_cents", "il budget non può essere negativo")
		}
		st.BudgetCents = in.BudgetCents
	}
	if in.ClearBudget {
		st.BudgetCents = nil
	}
	if in.EstimateBasis != nil {
		switch *in.EstimateBasis {
		case "low", "mid", "high":
			st.EstimateBasis = *in.EstimateBasis
		default:
			return st, engine.InvalidValue("estimate_basis", "valore non ammesso (low, mid, high)")
		}
	}
	if in.ExcludedPhases != nil {
		st.ExcludedPhases = *in.ExcludedPhases
	}
	if in.RankRoles != nil {
		for _, r := range *in.RankRoles {
			ok, err := portfoliosql.New(tx).ObjectRoleExists(ctx, r)
			if err != nil {
				return st, err
			}
			if !ok {
				return st, engine.NotFound("rank_roles", "role", "ruolo %q inesistente", r)
			}
		}
		st.RankRoles = *in.RankRoles
	}
	if st.ExcludedPhases == nil {
		st.ExcludedPhases = []string{}
	}
	if st.RankRoles == nil {
		st.RankRoles = []string{}
	}
	if err := portfoliosql.New(tx).UpsertPortfolioSettings(ctx, portfoliosql.UpsertPortfolioSettingsParams{MandatoryFirst: st.MandatoryFirst,
		BudgetCents: st.BudgetCents, EstimateBasis: st.EstimateBasis, ExcludedPhases: st.ExcludedPhases, RankRoles: st.RankRoles,
		UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return st, err
	}
	ev := audit.Event{Action: "portfolio.settings", EntityType: "portfolio_settings", ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
	if err := audit.AppendPayload(ctx, tx, ev, settingsPayload{BudgetCents: st.BudgetCents, EstimateBasis: st.EstimateBasis,
		ExcludedPhases: st.ExcludedPhases, MandatoryFirst: st.MandatoryFirst, RankRoles: st.RankRoles}); err != nil {
		return st, err
	}
	return GetSettings(ctx, tx)
}

// Item è una riga della graduatoria.
type Item struct {
	// BudgetApproved: il budget della richiesta è già approvato e già tolto dal budget disponibile (base «residuo»).
	BudgetApproved     bool       `json:"budget_approved,omitempty"`
	Position           int        `json:"position"`
	ID                 string     `json:"id"`
	Key                string     `json:"key"`
	Title              string     `json:"title"`
	State              string     `json:"state"`
	StateCategory      string     `json:"state_category"`
	IsMandatory        bool       `json:"is_mandatory"`
	Driver             *string    `json:"driver"`
	RegulatoryDeadline *time.Time `json:"regulatory_deadline"`
	DesiredDate        *time.Time `json:"desired_date"`
	EstimateLowCents   *int64     `json:"estimate_low_cents"`
	EstimateHighCents  *int64     `json:"estimate_high_cents"`
	// EstimateCents: la stima che si somma (secondo estimate_basis); nil se manca.
	EstimateCents *int64   `json:"estimate_cents"`
	Score         *float64 `json:"score"`
	ScoreVersion  *int     `json:"score_version"`
	ScoreStale    bool     `json:"score_stale"` // dato con una versione non più corrente
	// ValuePerCost: punti di punteggio per 100 k€ di stima.
	ValuePerCost    *float64   `json:"value_per_cost"`
	CumulativeCents int64      `json:"cumulative_cents"`
	Funded          *bool      `json:"funded"` // nil se non c'è un budget
	Pinned          bool       `json:"pinned"` // posizione forzata a mano
	PinReason       *string    `json:"pin_reason"`
	PinnedBy        *string    `json:"pinned_by"`
	PinnedAt        *time.Time `json:"pinned_at"`
	CanMove         bool       `json:"can_move"`
	pin             int
	createdAt       time.Time
}

// Ranking è la graduatoria del portafoglio.
type Ranking struct {
	Items       []*Item  `json:"items"`
	Settings    Settings `json:"settings"`
	BudgetCents *int64   `json:"budget_cents"` // budget usato (impostazioni o simulazione)
	TotalCents  int64    `json:"total_cents"`
	FundedCents int64    `json:"funded_cents"`
	FundedCount int      `json:"funded_count"`
	// Cut: numero di richieste sopra la linea di taglio (nil senza budget).
	Cut       *int `json:"cut"`
	Mandatory int  `json:"mandatory"` // obblighi normativi in graduatoria
	CanAdmin  bool `json:"can_admin"`
	Scorecard *Ref `json:"scorecard"`
	// BudgetSource dice da dove viene il budget: dal plafond di un esercizio, impostato a mano o assente.
	BudgetSource BudgetSource `json:"budget_source"`
	// Scope c'è quando la graduatoria è ristretta a un'area e a un periodo.
	Scope *Scope `json:"scope,omitempty"`
}

// RankFilter restringe la graduatoria: richieste dell'unità (e di quelle sotto) e del periodo di competenza
// indicato, oppure senza un periodo assegnato.
type RankFilter struct {
	UnitID   string
	PeriodID string
	// ResidualAllocationID: il budget della graduatoria è il residuo di questo nodo (da cui i budget approvati sono già
	// stati tolti): le richieste con un budget approvato su quel nodo non entrano nel cumulato.
	ResidualAllocationID string
	// ResidualFiscalYearID: il budget è il residuo di questo esercizio (da cui gli approvati sono già stati tolti), anche
	// se non è collegato alla graduatoria (plafond proposto dalla cabina).
	ResidualFiscalYearID string
}

// Scope descrive l'area e il periodo scelti e lo stanziamento da cui viene il budget (compilato dall'API).
type Scope struct {
	UnitID         string `json:"unit_id"`
	Unit           string `json:"unit"`
	PeriodID       string `json:"period_id,omitempty"`
	Period         string `json:"period,omitempty"`
	AllocationID   string `json:"allocation_id,omitempty"`
	AllocatedCents int64  `json:"allocated_cents"`
	ResidualCents  int64  `json:"residual_cents"`
	// HasAllocation è falso quando l'area non ha uno stanziamento nel periodo (o non si vede).
	HasAllocation bool `json:"has_allocation"`
}

// BudgetSource è l'origine del budget della graduatoria. Suggested è l'esercizio in corso con un plafond,
// quando il budget non viene da un esercizio: la pagina propone di usarlo.
type BudgetSource struct {
	Kind       string         `json:"kind"` // fiscal_year | manual | none
	FiscalYear string         `json:"fiscal_year,omitempty"`
	Basis      string         `json:"basis,omitempty"` // envelope (plafond) | residual (residuo)
	Suggested  *SuggestedYear `json:"suggested"`
}

type SuggestedYear struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	EnvelopeCents int64  `json:"envelope_cents"`
}

// budgetSource legge il collegamento con la Finanza (impostazioni dell'esercizio che alimenta la graduatoria).
func budgetSource(ctx context.Context, tx pgx.Tx, budget *int64) (BudgetSource, error) {
	src := BudgetSource{Kind: "none"}
	if budget != nil {
		src.Kind = "manual"
	}
	q := portfoliosql.New(tx)
	fin, err := q.FinanceBudgetSource(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return src, err
	}
	if err == nil {
		src.Kind, src.FiscalYear, src.Basis = "fiscal_year", fin.Name, fin.PortfolioBasis
		return src, nil
	}
	y, err := q.SuggestedFiscalYear(ctx)
	if err == nil {
		src.Suggested = &SuggestedYear{ID: y.ID, Name: y.Name, EnvelopeCents: y.EnvelopeCents}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return src, err
	}
	return src, nil
}

// Ref identifica la versione corrente della scorecard.
type Ref struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Version int    `json:"version"`
}

const rankLimit = 2000

// Ranking calcola la graduatoria: prima gli obblighi normativi (se configurato), poi il
// punteggio; le posizioni forzate a mano si inseriscono al loro posto nel proprio gruppo.
// budget, se non nil, simula un budget diverso da quello salvato.
func (s *Service) Ranking(ctx context.Context, tx pgx.Tx, actor engine.Actor, budget *int64) (*Ranking, error) {
	return s.RankingFor(ctx, tx, actor, budget, RankFilter{})
}

// rankingItems legge le richieste candidate alla graduatoria, già nell'ordine di punteggio (al massimo rankLimit).
func rankingItems(ctx context.Context, tx pgx.Tx, st Settings, f RankFilter) ([]*Item, error) {
	rows, err := portfoliosql.New(tx).RankingItems(ctx, portfoliosql.RankingItemsParams{ExcludedPhases: st.ExcludedPhases,
		MandatoryFirst: st.MandatoryFirst, RowLimit: rankLimit, UnitID: f.UnitID, PeriodID: f.PeriodID})
	if err != nil {
		return nil, err
	}
	all := make([]*Item, 0, len(rows))
	for _, r := range rows {
		it := &Item{ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State, StateCategory: r.StateCategory, IsMandatory: r.IsMandatory,
			Driver: r.Driver, RegulatoryDeadline: r.RegulatoryDeadline, DesiredDate: r.DesiredDate, EstimateLowCents: r.EstimateLowCents,
			EstimateHighCents: r.EstimateHighCents, Score: r.Score, ScoreStale: r.ScoreStale, pin: int(r.Pin), createdAt: r.CreatedAt}
		if r.ScoreVersion != nil {
			v := int(*r.ScoreVersion)
			it.ScoreVersion = &v
		}
		it.Pinned = it.pin > 0
		if it.Pinned {
			it.PinReason, it.PinnedBy, it.PinnedAt = r.RankReason, r.PinnedBy, r.RankSetAt
		}
		all = append(all, it)
	}
	return all, nil
}

// orderGroups mette in graduatoria prima gli obblighi normativi (se previsto) e poi le altre richieste, rispettando i
// blocchi fissati; restituisce l'elenco ordinato e il numero di obblighi.
func orderGroups(st Settings, all []*Item) ([]*Item, int) {
	out := &Ranking{Items: []*Item{}}
	var groups [][]*Item
	if st.MandatoryFirst {
		var m, o []*Item
		for _, it := range all {
			if it.IsMandatory {
				m = append(m, it)
			} else {
				o = append(o, it)
			}
		}
		groups = [][]*Item{m, o}
		out.Mandatory = len(m)
	} else {
		groups = [][]*Item{all}
		for _, it := range all {
			if it.IsMandatory {
				out.Mandatory++
			}
		}
	}
	for _, g := range groups {
		out.Items = append(out.Items, placePins(g)...)
	}
	return out.Items, out.Mandatory
}

// markPositionsAndCut assegna posizione, stima, valore per costo e cumulato a ogni richiesta e calcola la linea di taglio rispetto al budget.
func markPositionsAndCut(out *Ranking, st Settings, approved map[string]bool) {
	// Posizioni, stime cumulate e linea di taglio.
	var cum int64
	// cumFunded: il cumulato delle richieste non approvate che stanno nel budget (si ferma alla linea di taglio). Una
	// richiesta già approvata sotto la linea mostra questo numero e non il cumulato dell'intera graduatoria, che non
	// si può confrontare con il residuo: «dentro il budget» con X ≤ budget.
	var cumFunded int64
	over := false
	for i, it := range out.Items {
		it.Position = i + 1
		it.EstimateCents = basis(st.EstimateBasis, it.EstimateLowCents, it.EstimateHighCents)
		it.BudgetApproved = approved[it.ID]
		if it.EstimateCents != nil {
			if !it.BudgetApproved {
				cum += *it.EstimateCents
			}
			if it.Score != nil && *it.EstimateCents > 0 {
				v := math.Round(*it.Score/(float64(*it.EstimateCents)/10_000_000)*10) / 10
				it.ValuePerCost = &v
			}
		}
		it.CumulativeCents = cum
		if out.BudgetCents != nil {
			funded := it.BudgetApproved || (!over && cum <= *out.BudgetCents)
			if !funded {
				over = true
			}
			if funded && !it.BudgetApproved {
				cumFunded = cum
			}
			if it.BudgetApproved {
				it.CumulativeCents = cumFunded
			}
			it.Funded = &funded
			if funded {
				out.FundedCount++
				out.FundedCents = cumFunded
			}
		}
	}
	out.TotalCents = cum
	if out.BudgetCents != nil {
		c := out.FundedCount
		out.Cut = &c
	}
}

// RankingFor è la graduatoria ristretta a un'area e a un periodo (filtro vuoto = tutto il portafoglio).
func (s *Service) RankingFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, budget *int64, f RankFilter) (*Ranking, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &Ranking{Settings: st, BudgetCents: st.BudgetCents, Items: []*Item{}, CanAdmin: actor.Has(rbac.PortfolioAdmin)}
	if budget != nil {
		out.BudgetCents = budget
	}
	if out.BudgetSource, err = budgetSource(ctx, tx, st.BudgetCents); err != nil {
		return nil, err
	}
	sc, err := portfoliosql.New(tx).CurrentRequestScorecard(ctx)
	if err == nil {
		out.Scorecard = &Ref{Key: sc.Key, Name: sc.Name, Version: int(sc.Version)}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	all, err := rankingItems(ctx, tx, st, f)
	if err != nil {
		return nil, err
	}

	out.Items, out.Mandatory = orderGroups(st, all)

	// Con il budget «residuo» gli approvati sono già stati tolti dal budget: non si contano due volte nel cumulato e
	// non possono mai stare sotto la linea di taglio.
	approved, err := s.approvedBudgetOf(ctx, tx, out, budget, f)
	if err != nil {
		return nil, err
	}

	markPositionsAndCut(out, st, approved)
	if err := s.markMovable(ctx, tx, actor, st, out.Items); err != nil {
		return nil, err
	}
	return out, nil
}

// approvedBudgetOf: gli elementi della graduatoria il cui budget è già approvato e già tolto dal budget disponibile
// (residuo del nodo dell'area, o residuo dell'esercizio che alimenta il portafoglio). Vuoto con un budget simulato o a
// base «plafond».
func (s *Service) approvedBudgetOf(ctx context.Context, tx pgx.Tx, rk *Ranking, simulated *int64, f RankFilter) (map[string]bool, error) {
	out := map[string]bool{}
	if rk.BudgetCents == nil || len(rk.Items) == 0 {
		return out, nil
	}
	q := portfoliosql.New(tx)
	var ids []string
	var err error
	switch {
	case f.ResidualAllocationID != "":
		ids, err = q.ApprovedBudgetElementsByAllocation(ctx, f.ResidualAllocationID)
	case f.ResidualFiscalYearID != "" && f.UnitID == "":
		ids, err = q.ApprovedBudgetElementsByFiscalYear(ctx, f.ResidualFiscalYearID)
	case simulated == nil && f.UnitID == "" && rk.BudgetSource.Kind == "fiscal_year" && rk.BudgetSource.Basis == "residual":
		ids, err = q.ApprovedBudgetElementsByPortfolioYear(ctx)
	default:
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// placePins inserisce le richieste con posizione forzata al loro posto (1 = prima del
// gruppo); a parità di posizione vince lo spostamento più recente.
func placePins(g []*Item) []*Item {
	var auto, pinned []*Item
	for _, it := range g {
		if it.Pinned {
			pinned = append(pinned, it)
		} else {
			auto = append(auto, it)
		}
	}
	slices.SortStableFunc(pinned, func(a, b *Item) int {
		if a.pin != b.pin {
			return a.pin - b.pin
		}
		return a.PinnedAt.Compare(*b.PinnedAt)
	})
	out := append([]*Item{}, auto...)
	for _, p := range pinned {
		i := min(p.pin-1, len(out))
		out = slices.Insert(out, i, p)
	}
	return out
}

func basis(b string, low, high *int64) *int64 {
	switch {
	case low == nil && high == nil:
		return nil
	case low == nil:
		return high
	case high == nil:
		return low
	}
	switch b {
	case "low":
		return low
	case "mid":
		v := (*low + *high) / 2
		return &v
	}
	return high
}

// markMovable: chi ha portfolio.admin sposta tutto; gli altri le richieste su cui hanno
// uno dei ruoli configurati (default PMO).
func (s *Service) markMovable(ctx context.Context, tx pgx.Tx, actor engine.Actor, st Settings, items []*Item) error {
	if actor.Has(rbac.PortfolioAdmin) {
		for _, it := range items {
			it.CanMove = true
		}
		return nil
	}
	if len(st.RankRoles) == 0 || len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	ok, err := portfoliosql.New(tx).MovableElements(ctx, portfoliosql.MovableElementsParams{ElementIds: ids, RoleKeys: st.RankRoles, Viewer: actor.MemberID})
	if err != nil {
		return err
	}
	for _, it := range items {
		it.CanMove = slices.Contains(ok, it.ID)
	}
	return nil
}

// MoveInput forza la posizione di una richiesta (1 = prima); nil torna all'ordine automatico.
type MoveInput struct {
	Position *int   `json:"position"`
	Reason   string `json:"reason"`
}

// Move forza a mano la posizione di una richiesta in graduatoria, con motivazione
// obbligatoria, voce nella storia e audit. Se gli obblighi normativi stanno in testa,
// la richiesta si sposta solo dentro il proprio gruppo.
func (s *Service) Move(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in MoveInput) (*Ranking, error) {
	el, err := s.loadRequest(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	allowed := actor.Has(rbac.PortfolioAdmin)
	if !allowed && len(st.RankRoles) > 0 {
		if allowed, err = engine.HasRole(ctx, tx, el.ID, actor.MemberID, st.RankRoles); err != nil {
			return nil, err
		}
	}
	if !allowed {
		return nil, engine.ErrForbidden
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return nil, engine.Required("reason", "serve una motivazione per cambiare l'ordine della graduatoria")
	}
	if len(in.Reason) > 1000 {
		return nil, engine.TooLong("reason", 1000, "motivazione troppo lunga (massimo 1000 caratteri)")
	}
	before, err := s.Ranking(ctx, tx, actor, nil)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(before.Items, func(it *Item) bool { return it.ID == el.ID })
	if idx < 0 {
		// I parametri del messaggio sono la mappa che chiede engine.InvalidParams: le chiavi servono ai cataloghi i18n.
		return nil, engine.InvalidParams("validation.portfolio.not_ranked", "position", map[string]any{"stage": el.State}, "la richiesta non è in graduatoria (fase %s)", el.State)
	}
	cur := before.Items[idx]
	stored, err := storedRank(in.Position, st, before, cur)
	if err != nil {
		return nil, err
	}
	if stored == nil && !cur.Pinned {
		return before, nil
	}
	// stored è già compreso tra 1 e il numero di richieste in graduatoria (al massimo rankLimit): la
	// conversione a 32 bit non può girare.
	var rank *int32
	if stored != nil {
		r := int32(*stored)
		rank = &r
	}
	if err := portfoliosql.New(tx).SetRank(ctx, portfoliosql.SetRankParams{ElementID: el.ID, Rank: rank, Reason: in.Reason,
		SetBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	after, err := s.Ranking(ctx, tx, actor, nil)
	if err != nil {
		return nil, err
	}
	to := 0
	for _, it := range after.Items {
		if it.ID == el.ID {
			to = it.Position
		}
	}
	if err := recordRank(ctx, tx, actor, el.ID, cur.Position, to, stored != nil, in.Reason); err != nil {
		return nil, err
	}
	return after, nil
}

// storedRank traduce la posizione chiesta in quella da salvare: nil riporta all'ordine automatico. Con gli obblighi
// normativi in testa la posizione si conta dentro il gruppo della richiesta.
func storedRank(position *int, st Settings, before *Ranking, cur *Item) (*int, error) {
	if position == nil {
		return nil, nil
	}
	p := *position
	if p < 1 || p > len(before.Items) {
		return nil, engine.OutOfRange("position", 1, len(before.Items), "posizione fuori dalla graduatoria (1-%d)", len(before.Items))
	}
	if st.MandatoryFirst {
		m := before.Mandatory
		switch {
		case cur.IsMandatory && p > m:
			return nil, engine.InvalidParams("validation.portfolio.position_mandatory_top", "position", map[string]any{"max": m}, "gli obblighi normativi restano in testa: posizione tra 1 e %d", m)
		case !cur.IsMandatory && p <= m:
			return nil, engine.InvalidParams("validation.portfolio.position_first_available", "position", map[string]any{"first": m + 1}, "gli obblighi normativi restano in testa: la prima posizione disponibile è %d", m+1)
		case !cur.IsMandatory:
			p -= m
		}
	}
	return &p, nil
}

// recordRank scrive la voce nella storia della richiesta e quella nel registro.
func recordRank(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string, from, to int, manual bool, reason string) error {
	field := "pinned"
	if !manual {
		field = "automatic"
	}
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "rank", field, rankAdded{Position: to, Reason: reason}, rankRemoved{Position: from}); err != nil {
		return err
	}
	ev := audit.Event{Action: "portfolio.rank", EntityType: "business_request", EntityID: elementID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
	return audit.AppendPayload(ctx, tx, ev, rankPayload{From: from, To: to, Manual: manual, ReasonLength: len(reason)})
}

// WriteCSV esporta la graduatoria (separatore ";" per Excel in italiano, importi in euro).
func (r *Ranking) WriteCSV(w io.Writer) error {
	if _, err := w.Write([]byte("\xef\xbb\xbf")); err != nil { // BOM: Excel riconosce l'UTF-8
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	euros := func(c *int64) string {
		if c == nil {
			return ""
		}
		return strings.ReplaceAll(fmt.Sprintf("%.2f", float64(*c)/100), ".", ",")
	}
	num := func(f *float64) string {
		if f == nil {
			return ""
		}
		return strings.ReplaceAll(fmt.Sprintf("%.1f", *f), ".", ",")
	}
	day := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format(time.DateOnly)
	}
	_ = cw.Write([]string{"posizione", "chiave", "titolo", "fase", "obbligo_normativo", "scadenza_normativa", "punteggio",
		"versione_scorecard", "stima_min_eur", "stima_max_eur", "stima_sommata_eur", "valore_per_100k", "cumulata_eur", "finanziata",
		"posizione_forzata", "motivazione"})
	for _, it := range r.Items {
		funded := ""
		if it.Funded != nil {
			funded = map[bool]string{true: "sì", false: "no"}[*it.Funded]
		}
		version := ""
		if it.ScoreVersion != nil {
			version = fmt.Sprint(*it.ScoreVersion)
		}
		reason := ""
		if it.Pinned && it.PinReason != nil {
			reason = *it.PinReason
		}
		cum := it.CumulativeCents
		_ = cw.Write([]string{fmt.Sprint(it.Position), it.Key, it.Title, it.State, map[bool]string{true: "sì", false: "no"}[it.IsMandatory],
			day(it.RegulatoryDeadline), num(it.Score), version, euros(it.EstimateLowCents), euros(it.EstimateHighCents), euros(it.EstimateCents),
			num(it.ValuePerCost), euros(&cum), funded, map[bool]string{true: "sì", false: "no"}[it.Pinned], reason})
	}
	cw.Flush()
	return cw.Error()
}
