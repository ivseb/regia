package tenant

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Language legge la lingua scelta per il tenant corrente; torna pgx.ErrNoRows se non ne ha una.
func Language(ctx context.Context, tx pgx.Tx) (string, error) {
	var l string
	err := tx.QueryRow(ctx, "select locale from tenant_language").Scan(&l)
	return l, err
}

// MemberLanguage legge la lingua scelta dal membro (nil se non ne ha scelta una).
func MemberLanguage(ctx context.Context, tx pgx.Tx, memberID string) (*string, error) {
	var member *string
	err := tx.QueryRow(ctx, "select locale from members where id = $1", memberID).Scan(&member)
	return member, err
}

// SetMemberLanguage salva la lingua del membro (nil toglie la scelta).
func SetMemberLanguage(ctx context.Context, tx pgx.Tx, memberID string, locale *string) error {
	_, err := tx.Exec(ctx, "update members set locale = $2, updated_at = now() where id = $1", memberID, locale)
	return err
}

// ClearLanguage toglie la lingua scelta per il tenant corrente.
func ClearLanguage(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "delete from tenant_language")
	return err
}

// SetLanguage salva la lingua del tenant corrente.
func SetLanguage(ctx context.Context, tx pgx.Tx, locale, memberID string) error {
	_, err := tx.Exec(ctx, `insert into tenant_language (tenant_id, locale, updated_by)
			values (app_tenant(), $1, $2)
			on conflict (tenant_id) do update set locale = excluded.locale, updated_by = excluded.updated_by, updated_at = now()`,
		locale, memberID)
	return err
}

// AccountAppearance legge la scelta di aspetto salvata nelle preferenze dell'account (JSON; «{}» se non c'è).
func AccountAppearance(ctx context.Context, tx pgx.Tx, accountID string) ([]byte, error) {
	var raw []byte
	err := tx.QueryRow(ctx, "select coalesce(preferences->'appearance', '{}'::jsonb) from accounts where id = $1", accountID).Scan(&raw)
	return raw, err
}

// SetAccountAppearance salva nelle preferenze dell'account le sole chiavi di aspetto scelte.
func SetAccountAppearance(ctx context.Context, tx pgx.Tx, accountID string, stored map[string]string) error {
	_, err := tx.Exec(ctx,
		"update accounts set preferences = jsonb_set(preferences, '{appearance}', $2::jsonb), updated_at = now() where id = $1",
		accountID, stored)
	return err
}

// AppearanceRow è l'aspetto predefinito del tenant.
type AppearanceRow struct {
	Theme, Font *string
	UpdatedAt   *time.Time
	UpdatedBy   *string
}

// ReadAppearance legge l'aspetto predefinito del tenant; torna pgx.ErrNoRows se non è stato scelto.
func ReadAppearance(ctx context.Context, tx pgx.Tx) (AppearanceRow, error) {
	var t AppearanceRow
	err := tx.QueryRow(ctx, "select theme, font, updated_at, updated_by from tenant_appearance").
		Scan(&t.Theme, &t.Font, &t.UpdatedAt, &t.UpdatedBy)
	return t, err
}

// SaveAppearance salva l'aspetto predefinito del tenant.
func SaveAppearance(ctx context.Context, tx pgx.Tx, theme, font *string, memberID string) error {
	_, err := tx.Exec(ctx, `insert into tenant_appearance (tenant_id, theme, font, updated_by)
			values (app_tenant(), $1, $2, $3)
			on conflict (tenant_id) do update set theme = excluded.theme, font = excluded.font,
			  updated_by = excluded.updated_by, updated_at = now()`, theme, font, memberID)
	return err
}
