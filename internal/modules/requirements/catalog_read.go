package requirements

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
)

// ---------------------------------------------------------------------------
// Versioni

// CatalogVersion è una versione di un catalogo.
type CatalogVersion struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Version     int         `json:"version"`
	Status      string      `json:"status"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Definition  *Definition `json:"definition"`
	Notes       string      `json:"notes"`
	CreatedAt   time.Time   `json:"created_at"`
	PublishedAt *time.Time  `json:"published_at"`
	PublishedBy *string     `json:"published_by"`
}

// catalogVersion costruisce la versione da una riga di lettura (gli elenchi hanno le stesse colonne).
func catalogVersion(r reqsql.CatalogVersionsByKeyRow) (*CatalogVersion, error) {
	v := &CatalogVersion{ID: r.ID, Key: r.Key, Version: int(r.Version), Status: r.Status, Name: r.Name, Description: r.Description, Notes: r.Notes,
		CreatedAt: r.CreatedAt, PublishedAt: r.PublishedAt, PublishedBy: r.DisplayName, Definition: &Definition{}}
	return v, json.Unmarshal(r.Definition, v.Definition)
}

func activeCatalogs(ctx context.Context, tx pgx.Tx) ([]*CatalogVersion, error) {
	rows, err := reqsql.New(tx).ActiveCatalogVersions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*CatalogVersion, len(rows))
	for i, r := range rows {
		if out[i], err = catalogVersion(reqsql.CatalogVersionsByKeyRow(r)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func catalogsByKey(ctx context.Context, tx pgx.Tx, key string) ([]*CatalogVersion, error) {
	rows, err := reqsql.New(tx).CatalogVersionsByKey(ctx, key)
	if err != nil {
		return nil, err
	}
	out := make([]*CatalogVersion, len(rows))
	for i, r := range rows {
		if out[i], err = catalogVersion(r); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CatalogSummary è un catalogo nell'elenco.
type CatalogSummary struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Version     *int       `json:"version"`
	PublishedAt *time.Time `json:"published_at"`
	Items       int        `json:"items"`
	Baselines   []Baseline `json:"baselines"`
	HasDraft    bool       `json:"has_draft"`
	DraftNumber *int       `json:"draft_version"`
	// CanEdit: l'attore può modificare e pubblicare questo catalogo.
	CanEdit bool `json:"can_edit"`
}

// Catalogs elenca i cataloghi con la versione corrente e l'eventuale bozza.
func (s *Service) Catalogs(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]CatalogSummary, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	vs, err := activeCatalogs(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := []CatalogSummary{}
	idx := map[string]int{}
	for _, v := range vs {
		i, ok := idx[v.Key]
		if !ok {
			i = len(out)
			idx[v.Key] = i
			out = append(out, CatalogSummary{Key: v.Key, Name: v.Name, Description: v.Description, Baselines: []Baseline{},
				CanEdit: scope.Can(engine.AreaRequirements, engine.KindReqCatalog, v.Key)})
		}
		c := &out[i]
		if v.Status == "draft" {
			c.HasDraft, c.DraftNumber = true, &v.Version
			if c.Version == nil {
				c.Name, c.Description = v.Name, v.Description
			}
			continue
		}
		c.Version, c.PublishedAt = &v.Version, v.PublishedAt
		c.Name, c.Description = v.Name, v.Description
		c.Items, c.Baselines = len(v.Definition.Items), v.Definition.Baselines
	}
	return out, nil
}

// Catalog è un catalogo con la versione corrente, la bozza e la storia delle versioni.
type Catalog struct {
	Key           string            `json:"key"`
	Current       *CatalogVersion   `json:"current"`
	Draft         *CatalogVersion   `json:"draft"`
	DraftProblems []engine.Problem  `json:"draft_problems"`
	Versions      []*CatalogVersion `json:"versions"`
	Requirements  int               `json:"requirements"` // requisiti nati dal catalogo
	CanEdit       bool              `json:"can_edit"`
}

// GetCatalog restituisce un catalogo.
func (s *Service) GetCatalog(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Catalog, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	vs, err := catalogsByKey(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, engine.ErrNotFound
	}
	c := &Catalog{Key: key, Versions: []*CatalogVersion{}, DraftProblems: []engine.Problem{}}
	var err2 error
	if c.CanEdit, err2 = engine.CanConfigure(ctx, tx, actor, engine.AreaRequirements, engine.KindReqCatalog, key); err2 != nil {
		return nil, err2
	}
	for _, v := range vs {
		switch v.Status {
		case "draft":
			c.Draft = v
			c.DraftProblems = v.Definition.Validate()
			refs, err := v.Definition.checkRefs(ctx, tx)
			if err != nil {
				return nil, err
			}
			c.DraftProblems = append(c.DraftProblems, refs...)
		case "published":
			c.Current = v
		}
		if v.Status != "draft" {
			c.Versions = append(c.Versions, &CatalogVersion{ID: v.ID, Key: v.Key, Version: v.Version, Status: v.Status, Name: v.Name,
				Notes: v.Notes, CreatedAt: v.CreatedAt, PublishedAt: v.PublishedAt, PublishedBy: v.PublishedBy})
		}
	}
	n, err := reqsql.New(tx).CountCatalogRequirements(ctx, key)
	if err != nil {
		return nil, err
	}
	c.Requirements = int(n)
	return c, nil
}
