package sandbox

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/engine"
	"regia/internal/platform/rbac"
)

// Env è la coppia principale/prova vista dal tenant attivo, con i permessi verificati su entrambi.
type Env struct {
	Role           string // del tenant attivo: principale | prova
	MainID, SbxID  string
	MainName       string
	SbxName        string
	WithSample     bool
	Baseline       map[string]string
	Member         map[string]string       // tenant → membro di chi agisce
	Actor          map[string]engine.Actor // tenant → attore con i permessi che ha lì
	SbxAdminMember string
}

// Link è la riga di collegamento tra principale e prova, vista da uno dei due tenant.
type Link struct {
	Role        string
	Linked      string
	WithSample  bool
	CreatedAt   time.Time
	RefreshedAt time.Time
	Baseline    map[string]string
}

// ReadLink legge il collegamento del tenant corrente; nil se non ce n'è.
func ReadLink(ctx context.Context, tx pgx.Tx) (*Link, error) {
	l := &Link{}
	err := tx.QueryRow(ctx, `select role, linked_tenant_id, with_sample, created_at, refreshed_at, baseline from sandbox_links`).
		Scan(&l.Role, &l.Linked, &l.WithSample, &l.CreatedAt, &l.RefreshedAt, &l.Baseline)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if l.Baseline == nil {
		l.Baseline = map[string]string{}
	}
	return l, err
}

// PermsIn legge i permessi di un membro in un tenant (come auth.loadTenant).
func PermsIn(ctx context.Context, tx pgx.Tx, tenantID, memberID string) ([]string, error) {
	if err := BindTo(ctx, tx, tenantID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select distinct unnest(r.permissions) from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, $1)`, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// IsAdmin dice se l'elenco dei permessi comprende l'amministrazione del tenant.
func IsAdmin(perms []string) bool {
	return slices.Contains(perms, "*") || slices.Contains(perms, rbac.TenantAdmin)
}

// Locale legge la lingua del tenant corrente (vuota se non è impostata).
func Locale(ctx context.Context, tx pgx.Tx) string {
	var lang string
	_ = tx.QueryRow(ctx, "select locale from tenant_language").Scan(&lang)
	return lang
}

// BaseCurrency legge la valuta di base di un tenant, fuori dalle regole di riga.
func BaseCurrency(ctx context.Context, owner *pgxpool.Pool, tenantID string) (string, error) {
	var currency string
	err := owner.QueryRow(ctx, "select base_currency from tenants where id = $1", tenantID).Scan(&currency)
	return currency, err
}

// DeleteTenant toglie un tenant appena creato, fuori dalle regole di riga.
func DeleteTenant(ctx context.Context, owner *pgxpool.Pool, tenantID string) error {
	_, err := owner.Exec(ctx, "delete from tenants where id = $1", tenantID)
	return err
}

// InsertMainLink registra nel principale il collegamento alla prova.
func InsertMainLink(ctx context.Context, tx pgx.Tx, sandboxTenantID string, withSample bool, memberID string) error {
	_, err := tx.Exec(ctx, `insert into sandbox_links (tenant_id, role, linked_tenant_id, with_sample, created_by)
			values (app_tenant(), 'main', $1, $2, $3)`, sandboxTenantID, withSample, memberID)
	return err
}

// InsertSandboxLink registra nella prova il collegamento al principale, con la baseline di partenza.
func InsertSandboxLink(ctx context.Context, tx pgx.Tx, mainTenantID string, withSample bool, adminMemberID string, baseline map[string]string) error {
	_, err := tx.Exec(ctx, `insert into sandbox_links (tenant_id, role, linked_tenant_id, with_sample, created_by, baseline)
			values (app_tenant(), 'sandbox', $1, $2, $3, $4)`, mainTenantID, withSample, adminMemberID, baseline)
	return err
}

// RefreshBaseline aggiorna baseline e data di riallineamento nella prova.
func RefreshBaseline(ctx context.Context, tx pgx.Tx, baseline map[string]string) error {
	_, err := tx.Exec(ctx, "update sandbox_links set baseline = $1, refreshed_at = now()", baseline)
	return err
}

// TouchRefreshed segna il riallineamento nel principale.
func TouchRefreshed(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "update sandbox_links set refreshed_at = now()")
	return err
}

// SetBaseline sostituisce la baseline della prova.
func SetBaseline(ctx context.Context, tx pgx.Tx, baseline map[string]string) error {
	_, err := tx.Exec(ctx, "update sandbox_links set baseline = $1", baseline)
	return err
}

// InsertPromotion registra una promozione nello storico del principale.
func InsertPromotion(ctx context.Context, tx pgx.Tx, sandboxTenantID, memberID string, items []byte, summary map[string]int) error {
	_, err := tx.Exec(ctx, `insert into sandbox_promotions (tenant_id, sandbox_tenant_id, promoted_by, items, summary)
			values (app_tenant(), $1, $2, $3, $4)`, sandboxTenantID, memberID, items, summary)
	return err
}

// PromotionHistory elenca le ultime promozioni del tenant corrente, con il nome di chi le ha fatte.
func PromotionHistory(ctx context.Context, tx pgx.Tx) ([]map[string]any, error) {
	rows, err := tx.Query(ctx, `select h.id, h.promoted_at, coalesce(m.display_name, ''), h.items, h.summary
			from sandbox_promotions h left join members m on m.tenant_id = h.tenant_id and m.id = h.promoted_by
			order by h.promoted_at desc limit 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, by string
		var at time.Time
		var list, summary any
		if err := rows.Scan(&id, &at, &by, &list, &summary); err != nil {
			return nil, err
		}
		items = append(items, map[string]any{"id": id, "promoted_at": at, "promoted_by": by, "items": list, "summary": summary})
	}
	rows.Close()
	return items, nil
}
