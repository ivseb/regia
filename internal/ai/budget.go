package ai

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
)

// price è il listino di un modello in dollari per milione di token. CacheRead è il prezzo
// dell'input letto dalla cache del prompt; zero = 10% dell'input (Anthropic).
type price struct{ In, Out, CacheRead float64 }

// Prezzi di listino noti, in dollari per milione di token. Il costo nel registro è una stima:
// il fornitore fattura con le sue regole (sconti, valuta, prezzi dei partner su Bedrock e
// Vertex), e l'amministratore può impostare i prezzi del fornitore. Fonti: listini ufficiali
// di Anthropic, OpenAI e Google (Gemini dal 1° dicembre 2026), verificati il 2026-11-27.
var listPrices = map[string]price{
	"claude-haiku-5-5":  {In: 0.10, Out: 0.50},
	"claude-sonnet-5-5": {In: 2, Out: 10},
	"claude-opus-5-5":   {In: 4, Out: 20},
	"claude-opus-5":     {In: 5, Out: 25},
	"claude-sonnet-5":   {In: 2, Out: 10},
	"claude-fable-5-2":  {In: 8, Out: 40},
	"claude-haiku-4-5":  {In: 1, Out: 5},
	// OpenAI: input in cache al 5% (Astra) e al 10% (Luna, Terra).
	"gpt-6.2-astra": {In: 8, Out: 40, CacheRead: 0.40},
	"gpt-6.1-terra": {In: 1, Out: 5, CacheRead: 0.10},
	"gpt-6-luna":    {In: 0.10, Out: 0.50, CacheRead: 0.01},
	// Google Gemini (cache implicita).
	"gemini-4-carbon":   {In: 4, Out: 20, CacheRead: 0.20},
	"gemini-4-hydrogen": {In: 1.50, Out: 7.50, CacheRead: 0.075},
}

// Moltiplicatori della cache del prompt sul prezzo dell'input quando il listino non dà il
// prezzo della lettura (listino Anthropic: lettura al 10%, scrittura con durata di 5 minuti
// al 125%).
const (
	cacheReadFactor  = 0.1
	cacheWriteFactor = 1.25
)

// listPrice cerca il listino del modello, anche con i prefissi dei cloud (Bedrock:
// «anthropic.», «eu.anthropic.»; Gemini: «models/»).
func listPrice(model string) (price, bool) {
	m := strings.TrimPrefix(model, "models/")
	if i := strings.LastIndex(m, "anthropic."); i >= 0 {
		m = m[i+len("anthropic."):]
	}
	p, ok := listPrices[m]
	return p, ok
}

// Cost stima il costo di una chiamata: prezzi del fornitore se impostati, altrimenti il
// listino noto del modello, altrimenti zero (modelli locali).
func Cost(p *ProviderRow, model string, in, out int64) float64 {
	return CostCached(p, model, in, 0, 0, out)
}

// CostCached è Cost con la cache del prompt: in è tutto l'input, di cui cacheRead letto dalla
// cache e cacheWrite scritto nella cache.
func CostCached(p *ProviderRow, model string, in, cacheRead, cacheWrite, out int64) float64 {
	lp, _ := listPrice(model)
	pin, pout := lp.In, lp.Out
	pread := lp.CacheRead
	if p != nil && p.PriceInput != nil {
		pin, pread = *p.PriceInput, 0
	}
	if p != nil && p.PriceOutput != nil {
		pout = *p.PriceOutput
	}
	if pread == 0 {
		pread = pin * cacheReadFactor
	}
	plain := max(in-cacheRead-cacheWrite, 0)
	return (float64(plain)*pin + float64(cacheRead)*pread + float64(cacheWrite)*pin*cacheWriteFactor + float64(out)*pout) / 1e6
}

// Stati del budget.
const (
	BudgetNone    = "none"    // nessun budget impostato
	BudgetOK      = "ok"      // sotto l'80%
	BudgetWarn    = "warn"    // dall'80%
	BudgetBlocked = "blocked" // dal 100%: le chiamate non partono
)

// Budget è il consumo del mese in corso rispetto ai limiti del tenant.
type Budget struct {
	Month       string   `json:"month"` // AAAA-MM nel fuso del tenant
	MonthStart  string   `json:"-"`
	SpentUSD    float64  `json:"spent_usd"`
	Tokens      int64    `json:"tokens"`
	LimitUSD    *float64 `json:"limit_usd"`
	LimitTokens *int64   `json:"limit_tokens"`
	// Percent è il più alto dei due rapporti (dollari e token).
	Percent float64 `json:"percent"`
	State   string  `json:"state"`
}

// budget calcola il consumo del mese dal registro delle chiamate (fuso del tenant).
func (s *Service) budget(ctx context.Context, tx pgx.Tx) (Budget, error) {
	var b Budget
	row, err := aisql.New(tx).MonthBudget(ctx)
	if err != nil {
		return b, err
	}
	b.Month, b.MonthStart, b.SpentUSD, b.Tokens, b.LimitUSD, b.LimitTokens = row.Month, row.MonthStart, row.SpentUsd, row.Tokens, row.LimitUsd, row.LimitTokens
	b.State = BudgetNone
	if b.LimitUSD != nil && *b.LimitUSD > 0 {
		b.Percent = max(b.Percent, 100*b.SpentUSD / *b.LimitUSD)
	}
	if b.LimitTokens != nil && *b.LimitTokens > 0 {
		b.Percent = max(b.Percent, 100*float64(b.Tokens)/float64(*b.LimitTokens))
	}
	if b.LimitUSD != nil || b.LimitTokens != nil {
		switch {
		case b.Percent >= 100:
			b.State = BudgetBlocked
		case b.Percent >= 80:
			b.State = BudgetWarn
		default:
			b.State = BudgetOK
		}
	}
	return b, nil
}

// Budget è il consumo del mese in corso (per l'API).
func (s *Service) Budget(ctx context.Context, tx pgx.Tx) (Budget, error) { return s.budget(ctx, tx) }

// UsageRow è una riga di riepilogo del consumo.
type UsageRow struct {
	Key          string  `json:"key"`
	Label        string  `json:"label"`
	Calls        int64   `json:"calls"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
	Errors       int64   `json:"errors"`
}

// CallView è una chiamata del registro.
type CallView struct {
	ID           string    `json:"id"`
	At           time.Time `json:"at"`
	Member       string    `json:"member"`
	Feature      string    `json:"feature"`
	Provider     string    `json:"provider"`
	Model        string    `json:"model"`
	Tier         string    `json:"tier"`
	InputTokens  int64     `json:"input_tokens"`
	OutputTokens int64     `json:"output_tokens"`
	CostUSD      float64   `json:"cost_usd"`
	Outcome      string    `json:"outcome"`
	ErrorCode    string    `json:"error_code"`
	DurationMS   int64     `json:"duration_ms"`
	PromptHash   string    `json:"prompt_sha256"`
}

// Usage è il consumo di un mese per l'amministratore.
type Usage struct {
	Month     string     `json:"month"`
	Budget    Budget     `json:"budget"`
	Total     UsageRow   `json:"total"`
	ByFeature []UsageRow `json:"by_feature"`
	ByMember  []UsageRow `json:"by_member"`
	ByModel   []UsageRow `json:"by_model"`
	Recent    []CallView `json:"recent"`
}

// Usage riassume il registro di un mese (AAAA-MM; vuoto = il mese in corso).
func (s *Service) Usage(ctx context.Context, tx pgx.Tx, month string) (*Usage, error) {
	b, err := s.budget(ctx, tx)
	if err != nil {
		return nil, err
	}
	if month == "" {
		month = b.Month
	}
	if _, err := time.Parse("2006-01", month); err != nil {
		return nil, invalid("month", "ai.month_invalid", "mese non valido (AAAA-MM)")
	}
	out := &Usage{Month: month, Budget: b}
	q := aisql.New(tx)
	feature, err := q.UsageByFeature(ctx, month)
	if err != nil {
		return nil, err
	}
	model, err := q.UsageByModel(ctx, month)
	if err != nil {
		return nil, err
	}
	member, err := q.UsageByMember(ctx, month)
	if err != nil {
		return nil, err
	}
	out.ByFeature = usageRows(feature)
	// Le tre query hanno le stesse colonne: la conversione fra i tipi generati è esatta.
	out.ByModel = usageRows(convertAll(model, func(r aisql.UsageByModelRow) aisql.UsageByFeatureRow { return aisql.UsageByFeatureRow(r) }))
	out.ByMember = usageRows(convertAll(member, func(r aisql.UsageByMemberRow) aisql.UsageByFeatureRow { return aisql.UsageByFeatureRow(r) }))
	for _, r := range out.ByFeature {
		out.Total.Calls += r.Calls
		out.Total.InputTokens += r.InputTokens
		out.Total.OutputTokens += r.OutputTokens
		out.Total.CostUSD += r.CostUSD
		out.Total.Errors += r.Errors
	}
	recent, err := q.RecentCalls(ctx, month)
	if err != nil {
		return nil, err
	}
	out.Recent = make([]CallView, len(recent))
	for i, r := range recent {
		out.Recent[i] = CallView{ID: r.ID, At: r.At, Member: r.Member, Feature: r.Feature, Provider: r.Provider, Model: r.Model, Tier: r.Tier,
			InputTokens: r.InputTokens, OutputTokens: r.OutputTokens, CostUSD: r.CostUsd, Outcome: r.Outcome, ErrorCode: r.ErrorCode,
			DurationMS: r.DurationMs, PromptHash: r.PromptSha256}
	}
	return out, nil
}

func usageRows(list []aisql.UsageByFeatureRow) []UsageRow {
	out := make([]UsageRow, len(list))
	for i, r := range list {
		out[i] = UsageRow{Key: r.Key, Label: r.Label, Calls: r.Calls, InputTokens: r.InputTokens, OutputTokens: r.OutputTokens, CostUSD: r.CostUsd, Errors: r.Errors}
	}
	return out
}

func convertAll[A, B any](list []A, f func(A) B) []B {
	out := make([]B, len(list))
	for i, v := range list {
		out[i] = f(v)
	}
	return out
}
