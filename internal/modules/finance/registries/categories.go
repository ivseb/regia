package registries

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
)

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
func applyCategoryInput(ctx context.Context, tx pgx.Tx, id string, c *finance.Category, in CategoryInput) error {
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
		} else if err := parentExists(ctx, tx, *in.ParentID); err != nil {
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
func SaveCategory(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CategoryInput) (*finance.Category, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	c := finance.Category{Nature: "opex", Sourcing: "internal", Active: true}
	if id != "" {
		row, err := structuresql.New(tx).GetCategory(ctx, id)
		c = finance.Category(row)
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
	return &c, record(ctx, tx, actor, action, "cost_category", c.ID, categoryAudit{Nature: c.Nature, Sourcing: c.Sourcing, Active: c.Active})
}

func parentExists(ctx context.Context, tx pgx.Tx, id string) error {
	ok, err := structuresql.New(tx).CostCategoryExists(ctx, id)
	if err == nil && !ok {
		err = engine.NotFound("parent_id", "", "valore inesistente")
	}
	return err
}
