package rbac

import (
	"context"
	"github.com/jackc/pgx/v5"
	"slices"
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

func Governance(ctx context.Context, tx pgx.Tx) (Rules, error) {
	var r Rules
	err := tx.QueryRow(ctx, `select coalesce((select rules from responsibility_rules where tenant_id=app_tenant()),'{}'::jsonb)`).Scan(&r)
	return r, err
}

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
