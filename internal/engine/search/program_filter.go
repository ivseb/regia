package search

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/platform/i18n"
)

// ProgramItems restringe prima della paginazione. La sintesi pubblica di un altro
// programma resta nella vista dedicata e non diventa un risultato di dettaglio.
func ProgramItems(ctx context.Context, tx pgx.Tx, a core.Actor, program string) ([]string, error) {
	if program == "" || program == "all" {
		return nil, nil
	}
	if !config.IsUUID(program) {
		return nil, core.InvalidValue("program", "%s", i18n.Tc(ctx, "programs.invalid"))
	}
	// Il perimetro di un'unità lo applicano già le regole di riga del database: qui servono solo le sintesi
	// pubblicate di un programma.
	q := elementsql.New(tx)
	if isProgram, err := q.IsProgramUnit(ctx, program); err != nil || !isProgram {
		return nil, err
	}
	items, err := q.ListProgramPublicationItems(ctx, elementsql.ListProgramPublicationItemsParams{
		ProgramID: program, MemberID: a.MemberID, IsAdmin: a.Has("tenant.admin")})
	if items == nil {
		items = []string{}
	}
	return items, err
}
