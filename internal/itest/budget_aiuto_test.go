package itest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

// budgetApprovato prepara un budget approvato per la richiesta (id o chiave): nel processo di partenza
// la richiesta entra in Approvazione solo con il budget approvato (verifica di usabilità, N2). Scrive
// direttamente nel database del tenant (esercizio e categoria di prova se mancano), così vale anche nei
// test che non preparano la finanza. Non spegne il controllo: lo soddisfa.
func budgetApprovato(t *testing.T, ref string) {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	var tenantID, elementID string
	if err := d.Owner.QueryRow(ctx, `select e.tenant_id::text, e.id::text from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		where e.id::text = $1 or s.key || '-' || e.number = $1 limit 1`, ref).Scan(&tenantID, &elementID); err != nil {
		t.Fatalf("budget di prova: richiesta %s non trovata: %v", ref, err)
	}
	if err := d.InTenant(ctx, tenantID, db.TenantOpts{Finance: true}, func(tx pgx.Tx) error {
		return insertBudgetApprovato(ctx, tx, elementID)
	}); err != nil {
		t.Fatalf("budget di prova per %s: %v", ref, err)
	}
}

// insertBudgetApprovato è budgetApprovato dentro una transazione del tenant già aperta.
func insertBudgetApprovato(ctx context.Context, tx pgx.Tx, elementID string) error {
	{
		var fy, cat string
		if err := tx.QueryRow(ctx, `select id::text from fiscal_years where status <> 'closed' order by start_date limit 1`).Scan(&fy); err != nil {
			if err != pgx.ErrNoRows {
				return err
			}
			if err := tx.QueryRow(ctx, `insert into fiscal_years (tenant_id, name, start_date, end_date) values (app_tenant(), 'Esercizio di prova', '2090-01-01', '2090-12-31')
				returning id::text`).Scan(&fy); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `select id::text from cost_categories order by code nulls last limit 1`).Scan(&cat); err != nil {
			if err != pgx.ErrNoRows {
				return err
			}
			if err := tx.QueryRow(ctx, `insert into cost_categories (tenant_id, name, nature, code) values (app_tenant(), 'Prova', 'opex', 'PROVA')
				returning id::text`).Scan(&cat); err != nil {
				return err
			}
		}
		var bid string
		if err := tx.QueryRow(ctx, `insert into budgets (tenant_id, element_id, fiscal_year_id, kind, version, status, approved_at, note)
			values (app_tenant(), $1, $2, 'requested', coalesce((select max(version) from budgets where element_id = $1 and fiscal_year_id = $2), 0) + 1,
			        'approved', now(), 'Budget di prova') returning id::text`, elementID, fy).Scan(&bid); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into budget_lines (tenant_id, budget_id, cost_category_id, amount_cents) values (app_tenant(), $1, $2, 1000000)`, bid, cat)
		return err
	}
}
