package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/engine"
	"regia/internal/modules/sandbox/internal/sandboxsql"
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
	row, err := sandboxsql.New(tx).GetSandboxLink(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l := &Link{Role: row.Role, Linked: row.LinkedTenantID, WithSample: row.WithSample, CreatedAt: row.CreatedAt, RefreshedAt: row.RefreshedAt}
	if len(row.Baseline) > 0 {
		if err := json.Unmarshal(row.Baseline, &l.Baseline); err != nil {
			return nil, err
		}
	}
	if l.Baseline == nil {
		l.Baseline = map[string]string{}
	}
	return l, nil
}

// PermsIn legge i permessi di un membro in un tenant (come auth.loadTenant).
func PermsIn(ctx context.Context, tx pgx.Tx, tenantID, memberID string) ([]string, error) {
	if err := BindTo(ctx, tx, tenantID); err != nil {
		return nil, err
	}
	return sandboxsql.New(tx).ListMemberPermissions(ctx, memberID)
}

// IsAdmin dice se l'elenco dei permessi comprende l'amministrazione del tenant.
func IsAdmin(perms []string) bool {
	return slices.Contains(perms, "*") || slices.Contains(perms, rbac.TenantAdmin)
}

// Locale legge la lingua del tenant corrente (vuota se non è impostata).
func Locale(ctx context.Context, tx pgx.Tx) string {
	lang, _ := sandboxsql.New(tx).GetTenantLocale(ctx)
	return lang
}

// BaseCurrency legge la valuta di base di un tenant, fuori dalle regole di riga.
func BaseCurrency(ctx context.Context, owner *pgxpool.Pool, tenantID string) (string, error) {
	return sandboxsql.New(owner).GetBaseCurrency(ctx, tenantID)
}

// DeleteTenant toglie un tenant appena creato, fuori dalle regole di riga.
func DeleteTenant(ctx context.Context, owner *pgxpool.Pool, tenantID string) error {
	return sandboxsql.New(owner).DeleteTenant(ctx, tenantID)
}

// InsertMainLink registra nel principale il collegamento alla prova.
func InsertMainLink(ctx context.Context, tx pgx.Tx, sandboxTenantID string, withSample bool, memberID string) error {
	return sandboxsql.New(tx).InsertMainLink(ctx, sandboxsql.InsertMainLinkParams{LinkedTenantID: sandboxTenantID, WithSample: withSample, CreatedBy: memberID})
}

// InsertSandboxLink registra nella prova il collegamento al principale, con la baseline di partenza.
func InsertSandboxLink(ctx context.Context, tx pgx.Tx, mainTenantID string, withSample bool, adminMemberID string, baseline map[string]string) error {
	raw, err := marshalMap(baseline)
	if err != nil {
		return err
	}
	return sandboxsql.New(tx).InsertSandboxLink(ctx, sandboxsql.InsertSandboxLinkParams{LinkedTenantID: mainTenantID, WithSample: withSample,
		CreatedBy: adminMemberID, Baseline: raw})
}

// RefreshBaseline aggiorna baseline e data di riallineamento nella prova.
func RefreshBaseline(ctx context.Context, tx pgx.Tx, baseline map[string]string) error {
	raw, err := marshalMap(baseline)
	if err != nil {
		return err
	}
	return sandboxsql.New(tx).RefreshBaseline(ctx, raw)
}

// TouchRefreshed segna il riallineamento nel principale.
func TouchRefreshed(ctx context.Context, tx pgx.Tx) error {
	return sandboxsql.New(tx).TouchRefreshed(ctx)
}

// SetBaseline sostituisce la baseline della prova.
func SetBaseline(ctx context.Context, tx pgx.Tx, baseline map[string]string) error {
	raw, err := marshalMap(baseline)
	if err != nil {
		return err
	}
	return sandboxsql.New(tx).SetBaseline(ctx, raw)
}

// InsertPromotion registra una promozione nello storico del principale.
func InsertPromotion(ctx context.Context, tx pgx.Tx, sandboxTenantID, memberID string, items []byte, summary map[string]int) error {
	raw, err := marshalMap(summary)
	if err != nil {
		return err
	}
	return sandboxsql.New(tx).InsertPromotion(ctx, sandboxsql.InsertPromotionParams{SandboxTenantID: sandboxTenantID, PromotedBy: memberID, Items: items, Summary: raw})
}

// marshalMap codifica una mappa come JSON; una mappa nulla diventa NULL, non il JSON «null».
func marshalMap[V any](m map[string]V) ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	return json.Marshal(m)
}

// Promotion è una promozione dello storico, con il nome di chi l'ha fatta.
type Promotion struct {
	ID         string          `json:"id"`
	PromotedAt time.Time       `json:"promoted_at"`
	PromotedBy string          `json:"promoted_by"`
	Items      json.RawMessage `json:"items"`
	Summary    json.RawMessage `json:"summary"`
}

// PromotionHistory elenca le ultime promozioni del tenant corrente, con il nome di chi le ha fatte.
func PromotionHistory(ctx context.Context, tx pgx.Tx) ([]Promotion, error) {
	rows, err := sandboxsql.New(tx).ListPromotions(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]Promotion, len(rows))
	for i, r := range rows {
		items[i] = Promotion{ID: r.ID, PromotedAt: r.PromotedAt, PromotedBy: r.PromotedBy, Items: r.Items, Summary: r.Summary}
	}
	return items, nil
}
