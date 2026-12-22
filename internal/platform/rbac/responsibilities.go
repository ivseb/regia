package rbac

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/rbac/internal/rbacsql"
)

// Rules si applica al tenant corrente, mai all'amministrazione di piattaforma.
type Rules struct {
	Mandates           bool `json:"mandates"`
	Coverage           bool `json:"coverage"`
	IndependentReviews bool `json:"independent_reviews"`
	ControlledDocs     bool `json:"controlled_docs"`
	IndependentBIA     bool `json:"independent_bia"`
	Benefits           bool `json:"benefits"`
	ConfigReason       bool `json:"config_reason"`
}

// Governance legge le regole di governo dell'organizzazione corrente nella transazione tx.
func Governance(ctx context.Context, tx pgx.Tx) (Rules, error) {
	var r Rules
	raw, err := rbacsql.New(tx).GovernanceRules(ctx)
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(raw, &r)
	return r, err
}

// Permissions espande perms nei permessi effettivi. Con gli incarichi attivi (Mandates), projects.plan, devsecops.admin e requirements.admin si ottengono solo se concessi espressamente, non da un permesso più ampio; chi ha il permesso totale o tenant.admin li riceve comunque.
func (r Rules) Permissions(perms []string) []string {
	if !r.Mandates || slices.Contains(perms, All) || slices.Contains(perms, "tenant.admin") {
		return Expand(perms)
	}
	return slices.DeleteFunc(Expand(perms), func(k string) bool {
		switch k {
		case "projects.plan", "devsecops.admin", "requirements.admin":
			return !slices.Contains(perms, k)
		}
		return false
	})
}
