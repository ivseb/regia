package finance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------
// Categorie e fonti di finanziamento
// ---------------------------------------------------------------------

// Category è una categoria di costo; Nature è capex o opex e Sourcing dice se il costo è interno o esterno.
type Category struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Code     *string `json:"code"`
	ParentID *string `json:"parent_id"`
	Nature   string  `json:"nature"`   // capex | opex
	Sourcing string  `json:"sourcing"` // internal | external
	Active   bool    `json:"active"`
}

// Categories elenca le categorie di costo, anche quelle disattivate; elenco vuoto, mai nil, in caso di errore.
func (s *Service) Categories(ctx context.Context, tx pgx.Tx) ([]Category, error) {
	rows, err := structuresql.New(tx).Categories(ctx)
	if err != nil {
		return []Category{}, err
	}
	out := make([]Category, 0, len(rows))
	for _, r := range rows {
		out = append(out, Category(r))
	}
	return out, nil
}

// CategoryInput è la creazione o la modifica di una categoria: un campo nil resta invariato.
type CategoryInput struct {
	Name     *string `json:"name"`
	Code     *string `json:"code"`
	ParentID *string `json:"parent_id"`
	Nature   *string `json:"nature"`
	Sourcing *string `json:"sourcing"`
	Active   *bool   `json:"active"`
}

// applyCategoryInput riporta sulla categoria i campi presenti nella richiesta, controllando nome, genitore, natura e provenienza.
func applyCategoryInput(ctx context.Context, tx pgx.Tx, id string, c *Category, in CategoryInput) error {
	if in.Name != nil {
		c.Name = strings.TrimSpace(*in.Name)
	}
	if c.Name == "" {
		return engine.Required("name", "serve un nome")
	}
	if in.Code != nil {
		v := strings.TrimSpace(*in.Code)
		c.Code = &v
		if v == "" {
			c.Code = nil
		}
	}
	if in.ParentID != nil {
		c.ParentID = in.ParentID
		if *in.ParentID == "" || *in.ParentID == id {
			c.ParentID = nil
		} else if err := exists(ctx, tx, "cost_categories", *in.ParentID, "parent_id"); err != nil {
			return err
		}
	}
	if in.Nature != nil {
		if *in.Nature != "capex" && *in.Nature != "opex" {
			return engine.InvalidValue("nature", "natura non ammessa (capex, opex)")
		}
		c.Nature = *in.Nature
	}
	if in.Sourcing != nil {
		if *in.Sourcing != "internal" && *in.Sourcing != "external" {
			return engine.InvalidValue("sourcing", "valore non ammesso (internal, external)")
		}
		c.Sourcing = *in.Sourcing
	}
	if in.Active != nil {
		c.Active = *in.Active
	}
	return nil
}

// SaveCategory crea (id vuoto) o modifica una categoria di costo; serve il permesso di scrittura sulla finanza.
// In creazione valgono opex, interna e attiva se non indicato.
func (s *Service) SaveCategory(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CategoryInput) (*Category, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	c := Category{Nature: "opex", Sourcing: "internal", Active: true}
	if id != "" {
		row, err := structuresql.New(tx).GetCategory(ctx, id)
		c = Category(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
	}
	if err := applyCategoryInput(ctx, tx, id, &c, in); err != nil {
		return nil, err
	}
	action := "cost_category.update"
	var err error
	if id == "" {
		c.ID, action = db.NewID(), "cost_category.create"
		err = structuresql.New(tx).InsertCategory(ctx, structuresql.InsertCategoryParams(c))
	} else {
		err = structuresql.New(tx).UpdateCategory(ctx, structuresql.UpdateCategoryParams(c))
	}
	if err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già una categoria con questo nome o codice")
		}
		return nil, err
	}
	return &c, s.audTyped(ctx, tx, actor, action, "cost_category", c.ID, categoryAudit{Nature: c.Nature, Sourcing: c.Sourcing, Active: c.Active})
}

// FundingSource è una fonte di finanziamento a cui si imputa il budget.
type FundingSource struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Code   *string `json:"code"`
	Active bool    `json:"active"`
}

// FundingSources elenca le fonti di finanziamento, anche quelle disattivate.
func (s *Service) FundingSources(ctx context.Context, tx pgx.Tx) ([]FundingSource, error) {
	rows, err := structuresql.New(tx).FundingSources(ctx)
	if err != nil {
		return []FundingSource{}, err
	}
	out := make([]FundingSource, 0, len(rows))
	for _, r := range rows {
		out = append(out, FundingSource(r))
	}
	return out, nil
}

// CreateFundingSource crea una fonte di finanziamento attiva; il nome è obbligatorio, il codice facoltativo. Serve il permesso di scrittura sulla finanza.
func (s *Service) CreateFundingSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, name, code string) (*FundingSource, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	f := FundingSource{ID: db.NewID(), Name: strings.TrimSpace(name), Active: true}
	if f.Name == "" {
		return nil, engine.Required("name", "serve un nome")
	}
	if c := strings.TrimSpace(code); c != "" {
		f.Code = &c
	}
	if err := structuresql.New(tx).InsertFundingSource(ctx, structuresql.InsertFundingSourceParams{ID: f.ID, Name: f.Name, Code: f.Code}); err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già una fonte con questo nome")
		}
		return nil, err
	}
	return &f, s.audTyped(ctx, tx, actor, "funding_source.create", "funding_source", f.ID, nil)
}

// FundingSourcePatch: i dati che cambiano di una fonte (nil = resta com'è; code "" lo toglie).
type FundingSourcePatch struct {
	Name   *string `json:"name"`
	Code   *string `json:"code"`
	Active *bool   `json:"active"`
}

// UpdateFundingSource rinomina, ricodifica, disattiva o riattiva una fonte di finanziamento. Una fonte disattivata resta sulle righe di budget che la usano e non si propone
// più per le nuove; non si elimina, così i budget già scritti restano leggibili.
func (s *Service) UpdateFundingSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in FundingSourcePatch) (*FundingSource, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	row, err := structuresql.New(tx).GetFundingSource(ctx, id)
	f := FundingSource(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	before := f
	if in.Name != nil {
		if f.Name = strings.TrimSpace(*in.Name); f.Name == "" {
			return nil, engine.Required("name", "serve un nome")
		}
	}
	if in.Code != nil {
		f.Code = nil
		if c := strings.TrimSpace(*in.Code); c != "" {
			f.Code = &c
		}
	}
	if in.Active != nil {
		f.Active = *in.Active
	}
	if err := structuresql.New(tx).UpdateFundingSource(ctx, structuresql.UpdateFundingSourceParams{ID: f.ID, Name: f.Name, Code: f.Code, Active: f.Active}); err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già una fonte con questo nome")
		}
		return nil, err
	}
	payload := fundingSourceAudit{Name: f.Name, Active: f.Active}
	if before.Name != f.Name {
		payload.PreviousName = before.Name
	}
	return &f, s.audTyped(ctx, tx, actor, "funding_source.update", "funding_source", f.ID, payload)
}

// ---------------------------------------------------------------------
// Cambi
// ---------------------------------------------------------------------

// ExchangeRate è un cambio storico: dal giorno ValidOn una unità della valuta vale RateToBase unità della valuta base.
type ExchangeRate struct {
	Currency   string  `json:"currency"`
	ValidOn    string  `json:"valid_on"`
	RateToBase float64 `json:"rate_to_base"` // 1 unità della valuta = rate_to_base unità della valuta base
}

// ExchangeRates elenca i cambi storici di una valuta.
func (s *Service) ExchangeRates(ctx context.Context, tx pgx.Tx, currency string) ([]ExchangeRate, error) {
	rows, err := structuresql.New(tx).ExchangeRates(ctx, currency)
	if err != nil {
		return []ExchangeRate{}, err
	}
	out := make([]ExchangeRate, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExchangeRate{Currency: r.Currency, ValidOn: r.ValidOn.Format(time.DateOnly), RateToBase: r.RateToBase})
	}
	return out, nil
}

// SetExchangeRate inserisce o corregge il cambio di una valuta per un giorno. Le voci già
// registrate non cambiano: conservano l'importo convertito e il cambio usato.
func (s *Service) SetExchangeRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ExchangeRate) (*ExchangeRate, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	cur, err := normCurrency(in.Currency, "")
	if err != nil || cur == "" {
		return nil, engine.InvalidValue("currency", "valuta non valida (codice ISO a tre lettere)")
	}
	if cur == base {
		return nil, engine.InvalidCode("validation.finance.base_currency_no_rate", "currency", "la valuta base non ha un cambio")
	}
	d, err := parseDate("valid_on", in.ValidOn)
	if err != nil {
		return nil, err
	}
	if in.RateToBase <= 0 {
		return nil, engine.InvalidCode("validation.finance.rate_not_positive", "rate_to_base", "il cambio deve essere positivo")
	}
	if err := structuresql.New(tx).SaveExchangeRate(ctx, structuresql.SaveExchangeRateParams{Currency: cur, ValidOn: d, RateToBase: in.RateToBase}); err != nil {
		return nil, err
	}
	out := ExchangeRate{Currency: cur, ValidOn: d.Format(time.DateOnly), RateToBase: in.RateToBase}
	return &out, s.audTyped(ctx, tx, actor, "exchange_rate.set", "exchange_rate", "", exchangeRateAudit{Currency: cur, ValidOn: out.ValidOn, RateToBase: in.RateToBase})
}

// DeleteExchangeRate toglie un cambio scritto per sbaglio. Un cambio con cui è già stato convertito un costo resta: senza,
// il costo non si potrebbe più ricalcolare; il suo valore si corregge salvandone uno nuovo per lo stesso giorno.
func (s *Service) DeleteExchangeRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, currency, validOn string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	cur, err := normCurrency(currency, "")
	if err != nil {
		return err
	}
	d, err := parseDate("valid_on", validOn)
	if err != nil {
		return err
	}
	q := structuresql.New(tx)
	used, err := q.CountCostsUsingRate(ctx, structuresql.CountCostsUsingRateParams{Currency: cur, ValidOn: d})
	if err != nil {
		return err
	}
	if used > 0 {
		return engine.InvalidParam("validation.finance.exchange_rate_in_use", "valid_on", "n", used,
			"il cambio è già usato da costi registrati (%d): non si toglie, ma si può correggere salvando un valore nuovo per lo stesso giorno", used)
	}
	rate, err := q.DeleteExchangeRate(ctx, structuresql.DeleteExchangeRateParams{Currency: cur, ValidOn: d})
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.audTyped(ctx, tx, actor, "exchange_rate.delete", "exchange_rate", "", exchangeRateAudit{Currency: cur, ValidOn: d.Format(time.DateOnly), RateToBase: rate})
}
