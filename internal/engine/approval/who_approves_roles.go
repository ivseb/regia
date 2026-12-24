package approval

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/platform/sqlval"
)

// «Chi approva» avvisa quando un passo chiede un ruolo che le richieste aperte non hanno. Prima si
// poteva scegliere come approvatore un ruolo che sulle richieste nessuno
// assegna: l'errore arrivava solo a chi chiedeva l'approvazione, con una chiave tecnica. Ora
// l'anteprima del salvataggio dice «N richieste aperte non hanno questo ruolo», ruolo per ruolo.

// roleGaps conta, per ogni ruolo citato dalle regole, le richieste aperte del tipo della politica che
// non lo hanno assegnato. Senza tipo (politiche dei moduli: budget, deroghe…) non dice nulla.
func roleGaps(ctx context.Context, tx pgx.Tx, typeID string, p Policy) ([]Change, error) {
	if typeID == "" {
		return nil, nil
	}
	seen := map[string]bool{}
	var roles []string
	for _, r := range p.Rules {
		for _, st := range r.Steps {
			for _, a := range st.Approvers {
				a, err := deciding(ctx, tx, a)
				if err != nil {
					return nil, err
				}
				if a.Role != "" && !seen[a.Role] {
					seen[a.Role] = true
					roles = append(roles, a.Role)
				}
			}
		}
	}
	if len(roles) == 0 {
		return nil, nil
	}
	rows, err := approvalsql.New(tx).RoleGaps(ctx, approvalsql.RoleGapsParams{TypeID: typeID, Roles: roles})
	if err != nil {
		return nil, err
	}
	out := []Change{}
	for _, r := range rows {
		out = append(out, Change{"role_missing_open", map[string]any{"role": r.Name, "role_key": sqlval.Deref(r.Key), "count": int(r.OpenCount)}})
	}
	return out, nil
}
