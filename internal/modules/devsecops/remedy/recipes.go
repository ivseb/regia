package remedy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// RecipeStrategies sono le strade di una ricetta, dalla più leggera alla più invasiva.
func RecipeStrategies() []string { return slices.Clone(metrics.FixStrategies) }

// ---------------------------------------------------------------------------
// Ricette

// Recipe è la strada consigliata per correggere un pacchetto.
type Recipe struct {
	ID          string    `json:"id"`
	Number      int       `json:"number"`
	Code        string    `json:"code"` // RC-n
	Package     string    `json:"package"`
	SafeVersion string    `json:"safe_version"`
	Strategy    string    `json:"strategy"`
	Parent      string    `json:"parent"`
	Notes       string    `json:"notes"`
	UpdatedBy   *string   `json:"updated_by"`
	UpdatedAt   time.Time `json:"updated_at"`
	Campaigns   int       `json:"campaigns"`
}

// RecipeInput è una ricetta nuova o modificata.
type RecipeInput struct {
	Package     string `json:"package"`
	SafeVersion string `json:"safe_version"`
	Strategy    string `json:"strategy"`
	Parent      string `json:"parent"`
	Notes       string `json:"notes"`
}

func recipeFromRow(r remedysql.RecipeByIDRow) Recipe {
	return Recipe{ID: r.ID, Number: int(r.Number), Code: fmt.Sprintf("RC-%d", r.Number), Package: r.Package, SafeVersion: r.SafeVersion, Strategy: r.Strategy,
		Parent: r.Parent, Notes: r.Notes, UpdatedBy: r.UpdatedByName, UpdatedAt: r.UpdatedAt, Campaigns: int(r.Campaigns)}
}

// ListRecipes elenca le ricette; pkg filtra per pacchetto (le ricette di quel pacchetto prima).
func (s *Service) ListRecipes(ctx context.Context, tx pgx.Tx, actor engine.Actor, pkg string) ([]Recipe, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := remedysql.New(tx).ListRecipes(ctx, strings.TrimSpace(pkg))
	if err != nil {
		return nil, err
	}
	out := make([]Recipe, 0, len(rows))
	for _, r := range rows {
		out = append(out, recipeFromRow(remedysql.RecipeByIDRow(r)))
	}
	return out, nil
}

func (in *RecipeInput) clean() error {
	in.Package, in.SafeVersion, in.Parent, in.Notes = core.Clip(in.Package, 300), core.Clip(in.SafeVersion, 120), core.Clip(in.Parent, 300), core.Clip(in.Notes, 4000)
	in.Strategy = strings.ToLower(strings.TrimSpace(in.Strategy))
	if in.Package == "" {
		return engine.Required("recipe.package", "indica il pacchetto da correggere")
	}
	if !slices.Contains(metrics.FixStrategies, in.Strategy) {
		return engine.InvalidCode("validation.devsecops.recipe_strategy", "recipe.strategy",
			"strada non valida (lockfile, direct, parent, major, override, base_image, os_packages, remove)")
	}
	if (in.Strategy == "parent" || in.Strategy == "override") && in.Parent == "" {
		return engine.InvalidCode("validation.devsecops.recipe_parent", "recipe.parent", "per una dipendenza indiretta indica il padre che la include")
	}
	return nil
}

// SaveRecipe crea (id vuoto) o modifica una ricetta. Solo chi fa sicurezza.
func (s *Service) SaveRecipe(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in RecipeInput) (*Recipe, error) {
	if !vulns.CanSecure(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	now := s.NowUTC()
	if id == "" {
		if err := core.Lock(ctx, tx, "dso/recipe-number"); err != nil {
			return nil, err
		}
		id = db.NewID()
		if err := remedysql.New(tx).InsertRecipe(ctx, remedysql.InsertRecipeParams{ID: id, Package: in.Package, SafeVersion: in.SafeVersion,
			Strategy: in.Strategy, Parent: in.Parent, Notes: in.Notes, ActorID: sqlval.OptionalString(actor.MemberID), At: now}); err != nil {
			return nil, err
		}
	} else {
		n, err := remedysql.New(tx).UpdateRecipe(ctx, remedysql.UpdateRecipeParams{Ref: id, Package: in.Package, SafeVersion: in.SafeVersion,
			Strategy: in.Strategy, Parent: in.Parent, Notes: in.Notes, ActorID: sqlval.OptionalString(actor.MemberID), At: now})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, engine.ErrNotFound
		}
	}
	row, err := remedysql.New(tx).RecipeByRef(ctx, id)
	if err != nil {
		return nil, err
	}
	r := recipeFromRow(remedysql.RecipeByIDRow(row))
	if err := remedyAudit(ctx, tx, actor, "devsecops.recipe_save", "vuln_recipe", r.ID, RecipeSaveAudit{Number: r.Number, Package: r.Package,
		Strategy: r.Strategy, SafeVersion: r.SafeVersion, Parent: r.Parent}); err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Service) recipeByID(ctx context.Context, tx pgx.Tx, id *string) (*Recipe, error) {
	if id == nil {
		return nil, nil
	}
	row, err := remedysql.New(tx).RecipeByID(ctx, *id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r := recipeFromRow(row)
	return &r, nil
}
