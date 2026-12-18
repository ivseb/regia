//go:build devtools

package itest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

// Il «Referente IT» è un ruolo della richiesta (it_contact), non un campo personalizzato.
func TestITContactRole(t *testing.T) {
	e := newOndataEnv(t, "datounico")
	ctx := context.Background()

	// Il ruolo nasce con il modulo.
	roles := 0
	if err := e.d.InTenant(ctx, e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select count(*) from stakeholder_roles where key = 'it_contact' and name = 'Referente IT'`).Scan(&roles)
	}); err != nil || roles != 1 {
		t.Fatalf("ruolo Referente IT: %d %v", roles, err)
	}
}

func listOf(v any) []any { l, _ := v.([]any); return l }
