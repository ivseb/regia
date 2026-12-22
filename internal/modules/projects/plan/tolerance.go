package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Tolleranze del singolo progetto (docs/development/projects.md §8). Il tenant ha le sue in
// Configurazione → Progetti; un progetto può averne di proprie, per esempio più strette per un
// progetto normativo. Le cambia chi governa il progetto, non chi lo pianifica: il PMO e lo sponsor
// del progetto, il governo del portafoglio e l'amministratore. Il PM le vede ma non le allarga da sé.

// toleranceRoles cambiano le tolleranze del progetto.
var toleranceRoles = []string{"pmo", "sponsor"}

// CanEditTolerance dice se l'attore può cambiare le tolleranze del progetto: gli amministratori, il PMO e lo sponsor.
func CanEditTolerance(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	if actor.Has("tenant.admin") || actor.Has("portfolio.admin") {
		return true, nil
	}
	return engine.HasRole(ctx, tx, projectID, actor.MemberID, toleranceRoles)
}
