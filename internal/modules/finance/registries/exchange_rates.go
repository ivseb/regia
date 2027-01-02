package registries

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/internal/structuresql"
)

// ExchangeRate è un cambio storico: dal giorno ValidOn una unità della valuta vale RateToBase unità della valuta base.
type ExchangeRate struct {
	Currency   string  `json:"currency"`
	ValidOn    string  `json:"valid_on"`
	RateToBase float64 `json:"rate_to_base"` // 1 unità della valuta = rate_to_base unità della valuta base
}

// ExchangeRates elenca i cambi storici di una valuta.
func ExchangeRates(ctx context.Context, tx pgx.Tx, currency string) ([]ExchangeRate, error) {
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
func SetExchangeRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ExchangeRate) (*ExchangeRate, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	base, err := finance.BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	cur, err := finance.NormCurrency(in.Currency, "")
	if err != nil || cur == "" {
		return nil, engine.InvalidValue("currency", "valuta non valida (codice ISO a tre lettere)")
	}
	if cur == base {
		return nil, engine.InvalidCode("validation.finance.base_currency_no_rate", "currency", "la valuta base non ha un cambio")
	}
	d, err := parseDay("valid_on", in.ValidOn)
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
	return &out, record(ctx, tx, actor, "exchange_rate.set", "exchange_rate", "", exchangeRateAudit{Currency: cur, ValidOn: out.ValidOn, RateToBase: in.RateToBase})
}

// DeleteExchangeRate toglie un cambio scritto per sbaglio. Un cambio con cui è già stato convertito un costo resta: senza,
// il costo non si potrebbe più ricalcolare; il suo valore si corregge salvandone uno nuovo per lo stesso giorno.
func DeleteExchangeRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, currency, validOn string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	cur, err := finance.NormCurrency(currency, "")
	if err != nil {
		return err
	}
	d, err := parseDay("valid_on", validOn)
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
	return record(ctx, tx, actor, "exchange_rate.delete", "exchange_rate", "", exchangeRateAudit{Currency: cur, ValidOn: d.Format(time.DateOnly), RateToBase: rate})
}

func parseDay(field, v string) (time.Time, error) {
	d, err := time.Parse(time.DateOnly, strings.TrimSpace(v))
	if err != nil {
		return d, engine.DateInvalid(field, "data non valida (AAAA-MM-GG)")
	}
	return d, nil
}
