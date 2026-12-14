package approval

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

func hasIndependent(rule Rule) bool {
	return slices.ContainsFunc(rule.Steps, func(s Step) bool { return s.Independent })
}

// bindIndependent è comune ad anteprima e richiesta. Non modifica i passi della
// politica condivisa fra le fasi. Esclude anche il gruppo che attesta la
// realizzazione nel primo passo, non solo il suo eventuale firmatario.
func bindIndependent(ctx context.Context, tx pgx.Tx, projectID, phaseID string, rule *Rule) error {
	if !hasIndependent(*rule) {
		return nil
	}
	if phaseID == "" {
		return engine.Invalid("phase", "Per la verifica indipendente serve una fase del piano.")
	}
	var workers []string
	if err := tx.QueryRow(ctx, `select array(select phase_contributors(p.id)::text)
    from plan_phases p where p.tenant_id=app_tenant() and p.project_id=$1 and p.id=$2`, projectID, phaseID).Scan(&workers); err != nil {
		return err
	}
	rule.Steps = slices.Clone(rule.Steps)
	for i, st := range rule.Steps {
		if st.Independent {
			rule.Steps[i].excluded = append([]string{}, workers...)
		}
		if i != 0 || st.Independent || len(rule.Steps) == 1 {
			continue
		}
		for _, a := range st.Approvers {
			var ids []string
			var err error
			switch {
			case a.Group != "":
				ids, err = engine.GroupMembers(ctx, tx, a.Group)
			case a.Role != "":
				ids, _, err = engine.RoleHolders(ctx, tx, projectID, []string{a.Role})
			case a.Member != "":
				ids = []string{a.Member}
			}
			if err != nil {
				return err
			}
			workers = append(workers, ids...)
		}
	}
	return nil
}
