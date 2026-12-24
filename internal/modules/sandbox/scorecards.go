package sandbox

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/sandbox/internal/sandboxsql"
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
	q := sandboxsql.New(tx)
	conflict, err := q.HasScorecardConflict(ctx, []byte(main))
	if err != nil {
		return err
	}
	if conflict {
		return ErrPublishedScorecard
	}
	if err := q.SupersedeScorecards(ctx, []byte(main)); err != nil {
		return err
	}
	// Il tipo è il padre della scheda e la cancellerebbe in cascata.
	// Scolleghiamo solo gli stati che saranno ricopiati prima dei tipi.
	return q.ClearScorecardTypeStates(ctx)
}

// copyTypes riscrive i tipi dalle righe JSON: l'INSERT … SELECT * da jsonb_populate_recordset legge
// la riga intera del tipo, forma che sqlc non sa tipizzare, e resta testuale.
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

// copyPublishedScorecards porta le schede pubblicate dell'origine: se l'arrivo ne ha già una uguale resta la sua, altrimenti
// viene superata e l'altra entra come versione successiva.
func copyPublishedScorecards(ctx context.Context, tx pgx.Tx, from, to string, remap Remapper) error {
	if err := BindTo(ctx, tx, from); err != nil {
		return err
	}
	rows, err := readRows(ctx, tx, "scorecards", "status = 'published'")
	if err != nil {
		return err
	}
	if err := BindTo(ctx, tx, to); err != nil {
		return err
	}
	q, raw := sandboxsql.New(tx), []byte(remap.apply(rows))
	if err := q.SupersedeReplacedScorecards(ctx, raw); err != nil {
		return err
	}
	return q.InsertMissingScorecards(ctx, raw)
}
