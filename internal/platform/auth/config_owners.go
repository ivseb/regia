package auth

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/rbac"
)

// Responsabili di un'area intera (tabella config_owners, migrazione 0166): per le aree che
// hanno un permesso proprio, l'incarico vale quel permesso (conformità, rischi e continuità
// dalla migrazione 0185, verifica di usabilità F23). Così i controlli sincroni del
// modulo DevSecOps e i menu dell'interfaccia (che leggono i permessi) non cambiano.
// Le altre aree (processi, valutazioni, portale, governance) restano fuori: il loro permesso
// (process.admin, portfolio.admin) è molto più largo dell'incarico, e le decide il motore
// con engine.CanConfigure.
var areaPermission = map[string]string{
	"requirements": rbac.RequirementsAdmin,
	"devsecops":    rbac.DevsecopsAdmin,
	"compliance":   rbac.GRCAdmin,
	"risks":        rbac.RiskAdmin,
	"continuity":   rbac.ContinuityAdmin,
}

// areaOwnerPermissions: i permessi che il membro ha perché è responsabile di un'area intera,
// per sé o tramite un suo gruppo.
func areaOwnerPermissions(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select distinct area from config_owners
		where kind = '' and area in ('requirements', 'devsecops', 'compliance', 'risks', 'continuity')
		  and (member_id = $1 or group_id in (select member_groups($1)))`, memberID)
	if err != nil {
		return nil, err
	}
	areas, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(areas))
	for _, a := range areas {
		if p := areaPermission[a]; p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

// AreaPermission: il permesso che dà l'incarico su tutta un'area (vuoto se l'area non ne ha uno).
// Serve a «Chi fa cosa» (internal/api/chi_fa_cosa.go), che conta i responsabili come chi ha il ruolo.
func AreaPermission(area string) string { return areaPermission[area] }
