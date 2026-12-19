package engine

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
)

// ProgramItems restringe prima della paginazione. La sintesi pubblica di un altro
// programma resta nella vista dedicata e non diventa un risultato di dettaglio.
func ProgramItems(ctx context.Context, tx pgx.Tx, a Actor, program string) ([]string, error) {
	if program == "" || program == "all" {
		return nil, nil
	}
	if !IsUUID(program) {
		return nil, InvalidValue("program", "%s", i18n.Tc(ctx, "programs.invalid"))
	}
	// Il perimetro di un'unità lo applicano già le regole di riga del database: qui servono solo le sintesi
	// pubblicate di un programma.
	var isProgram bool
	if err := tx.QueryRow(ctx, `select exists (select from org_units where id = $1 and kind = 'program')`, program).Scan(&isProgram); err != nil || !isProgram {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select p.element_id from program_publications p
 join live_programs() w on w.id=p.program_id
 join live_programs() v on v.id=$1
 where ($3 or v.id in(select program_id from program_duties($2)))
 and (p.program_id=v.id or exists(select from program_participants x where x.element_id=p.element_id and x.program_id=v.id))`,
		program, a.MemberID, a.Has("tenant.admin"))
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if items == nil {
		items = []string{}
	}
	return items, err
}
