package sandbox

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Le schede hanno lo stesso id nelle due organizzazioni. Una pubblicazione
// locale, anche di una bozza copiata, non si può cancellare né sovrascrivere.
func preserveScorecards(ctx context.Context, tx pgx.Tx, mainID, sbxID string) error {
	if err := BindTo(ctx, tx, mainID); err != nil {
		return err
	}
	main, err := readRows(ctx, tx, "scorecards", "status <> 'draft'")
	if err != nil {
		return err
	}
	if err := BindTo(ctx, tx, sbxID); err != nil {
		return err
	}
	var conflict bool
	err = tx.QueryRow(ctx, `with local_cards as (select * from scorecards for update)
		select exists (
			select from local_cards s where s.status <> 'draft' and not exists (
				select from jsonb_populate_recordset(null::scorecards, $1::jsonb) m
				where m.id = s.id and (m.status = s.status or m.status = 'superseded')
				and (m.key,m.version,m.name,m.method,m.criteria,m.scorer_roles,m.description,m.type_id)
				is not distinct from (s.key,s.version,s.name,s.method,s.criteria,s.scorer_roles,s.description,s.type_id)
			)
		)`, main).Scan(&conflict)
	if err != nil {
		return err
	}
	if conflict {
		return ErrPublishedScorecard
	}
	if _, err := tx.Exec(ctx, `update scorecards s set status = 'superseded'
		from jsonb_populate_recordset(null::scorecards, $1::jsonb) m
		where s.id = m.id and s.status = 'published' and m.status = 'superseded'`, main); err != nil {
		return err
	}
	// Il tipo è il padre della scheda e la cancellerebbe in cascata.
	// Scolleghiamo solo gli stati che saranno ricopiati prima dei tipi.
	_, err = tx.Exec(ctx, `update element_types set state_set_id = null
		where id in (select type_id from scorecards where status <> 'draft')`)
	return err
}

func copyTypes(ctx context.Context, tx pgx.Tx, rows string) error {
	_, err := tx.Exec(ctx, `insert into element_types
		select * from jsonb_populate_recordset(null::element_types, $1::jsonb)
		on conflict (tenant_id, id) do update set
		key=excluded.key, name=excluded.name, module=excluded.module, extension=excluded.extension,
		icon=excluded.icon, color=excluded.color, state_set_id=excluded.state_set_id,
		workflow_id=excluded.workflow_id, is_system=excluded.is_system, portal_enabled=excluded.portal_enabled,
		created_at=excluded.created_at, updated_at=excluded.updated_at, plural_name=excluded.plural_name,
		description=excluded.description, labels=excluded.labels, archived_at=excluded.archived_at,
		ref_prefix=excluded.ref_prefix`, rows)
	return err
}
