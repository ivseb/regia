package tenant

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/tenant/internal/tenantsql"
)

// Language legge la lingua scelta per il tenant corrente; torna pgx.ErrNoRows se non ne ha una.
func Language(ctx context.Context, tx pgx.Tx) (string, error) {
	return tenantsql.New(tx).TenantLanguage(ctx)
}

// MemberLanguage legge la lingua scelta dal membro (nil se non ne ha scelta una).
func MemberLanguage(ctx context.Context, tx pgx.Tx, memberID string) (*string, error) {
	return tenantsql.New(tx).MemberLanguage(ctx, memberID)
}

// SetMemberLanguage salva la lingua del membro (nil toglie la scelta).
func SetMemberLanguage(ctx context.Context, tx pgx.Tx, memberID string, locale *string) error {
	return tenantsql.New(tx).SetMemberLanguage(ctx, tenantsql.SetMemberLanguageParams{Locale: locale, ID: memberID})
}

// ClearLanguage toglie la lingua scelta per il tenant corrente.
func ClearLanguage(ctx context.Context, tx pgx.Tx) error {
	return tenantsql.New(tx).ClearTenantLanguage(ctx)
}

// SetLanguage salva la lingua del tenant corrente.
func SetLanguage(ctx context.Context, tx pgx.Tx, locale, memberID string) error {
	return tenantsql.New(tx).UpsertTenantLanguage(ctx, tenantsql.UpsertTenantLanguageParams{Locale: locale, MemberID: memberID})
}

// AccountAppearance legge la scelta di aspetto salvata nelle preferenze dell'account (JSON; «{}» se non c'è).
func AccountAppearance(ctx context.Context, tx pgx.Tx, accountID string) ([]byte, error) {
	return tenantsql.New(tx).AccountAppearance(ctx, accountID)
}

// SetAccountAppearance salva nelle preferenze dell'account le sole chiavi di aspetto scelte.
// Una mappa nulla arriva al database come NULL, come quando la passava pgx.
func SetAccountAppearance(ctx context.Context, tx pgx.Tx, accountID string, stored map[string]string) error {
	var raw []byte
	if stored != nil {
		var err error
		if raw, err = json.Marshal(stored); err != nil {
			return err
		}
	}
	return tenantsql.New(tx).SetAccountAppearance(ctx, tenantsql.SetAccountAppearanceParams{Stored: raw, ID: accountID})
}

// AppearanceRow è l'aspetto predefinito del tenant.
type AppearanceRow struct {
	Theme, Font *string
	UpdatedAt   *time.Time
	UpdatedBy   *string
}

// ReadAppearance legge l'aspetto predefinito del tenant; torna pgx.ErrNoRows se non è stato scelto.
func ReadAppearance(ctx context.Context, tx pgx.Tx) (AppearanceRow, error) {
	row, err := tenantsql.New(tx).TenantAppearance(ctx)
	if err != nil {
		return AppearanceRow{}, err
	}
	return AppearanceRow{Theme: row.Theme, Font: row.Font, UpdatedAt: &row.UpdatedAt, UpdatedBy: row.UpdatedBy}, nil
}

// SaveAppearance salva l'aspetto predefinito del tenant.
func SaveAppearance(ctx context.Context, tx pgx.Tx, theme, font *string, memberID string) error {
	return tenantsql.New(tx).UpsertTenantAppearance(ctx, tenantsql.UpsertTenantAppearanceParams{Theme: theme, Font: font, MemberID: memberID})
}
