package registries

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
)

// FundingSource è una fonte di finanziamento a cui si imputa il budget.
type FundingSource struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Code   *string `json:"code"`
	Active bool    `json:"active"`
}

// FundingSources elenca le fonti di finanziamento, anche quelle disattivate.
func FundingSources(ctx context.Context, tx pgx.Tx) ([]FundingSource, error) {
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
func CreateFundingSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, name, code string) (*FundingSource, error) {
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
	return &f, record(ctx, tx, actor, "funding_source.create", "funding_source", f.ID, nil)
}

// FundingSourcePatch: i dati che cambiano di una fonte (nil = resta com'è; code "" lo toglie).
type FundingSourcePatch struct {
	Name   *string `json:"name"`
	Code   *string `json:"code"`
	Active *bool   `json:"active"`
}

// UpdateFundingSource rinomina, ricodifica, disattiva o riattiva una fonte di finanziamento. Una fonte disattivata resta sulle righe di budget che la usano e non si propone
// più per le nuove; non si elimina, così i budget già scritti restano leggibili.
func UpdateFundingSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in FundingSourcePatch) (*FundingSource, error) {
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
	return &f, record(ctx, tx, actor, "funding_source.update", "funding_source", f.ID, payload)
}
