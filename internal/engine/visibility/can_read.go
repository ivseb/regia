package visibility

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/controlsql"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/sqlval"
)

// Chi legge quali elementi. La regola è scritta una volta sola, per un elenco: un elemento solo è un elenco di uno.
// Così una pagina con centinaia di voci fa le stesse poche letture di una scheda, e non esistono due versioni
// della regola che possano divergere.

// CanRead dice se l'attore legge l'elemento, con le regole di CanReadMany.
func (s *Service) CanRead(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (bool, error) {
	ok, err := s.CanReadMany(ctx, tx, actor, []string{elementID})
	return ok[strings.ToLower(elementID)], err
}

// CanReadMany dice quali elementi dell'elenco l'attore legge (id in minuscolo; chi manca non si legge). Con
// element.read si legge tutto ciò che non è riservato; il richiedente del portale vede solo gli elementi in cui è
// segnalatore o stakeholder.
func (s *Service) CanReadMany(ctx context.Context, tx pgx.Tx, actor core.Actor, ids []string) (map[string]bool, error) {
	out := make(map[string]bool, len(ids))
	left := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id = strings.ToLower(id); !seen[id] {
			seen[id] = true
			left = append(left, id)
		}
	}
	// Riservatezza della singola richiesta (confidentiality.go): vale prima di ogni altro permesso.
	hidden, err := confHiddenAmong(ctx, tx, actor, left)
	if err != nil {
		return nil, err
	}
	left = without(left, hidden)
	// Lettura per tipo (type_reads.go): rischi, incidenti e fornitori hanno un permesso proprio.
	if hidden, err = typeHiddenAmong(ctx, tx, actor, left); err != nil {
		return nil, err
	}
	left = without(left, hidden)
	// Accesso per spazio (space_access.go): uno spazio riservato decide da solo, un ruolo
	// sullo spazio concede la lettura anche senza element.read.
	granted, left, err := readableBySpace(ctx, tx, actor, left)
	if err != nil {
		return nil, err
	}
	mark(out, granted)
	if actor.Has("element.read") {
		mark(out, left)
		return out, nil
	}
	if granted, err = readableByUnit(ctx, tx, actor, left); err != nil {
		return nil, err
	}
	mark(out, granted)
	if left = without(left, granted); len(left) == 0 {
		return out, nil
	}
	granted, err = elementsql.New(tx).ParticipantAmong(ctx, elementsql.ParticipantAmongParams{Ids: left, MemberID: actor.MemberID})
	if err != nil {
		return nil, err
	}
	mark(out, granted)
	return out, nil
}

func mark(out map[string]bool, ids []string) {
	for _, id := range ids {
		out[id] = true
	}
}

func without(ids, drop []string) []string {
	if len(drop) == 0 {
		return ids
	}
	gone := map[string]bool{}
	mark(gone, drop)
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return gone[id] })
}

// confHiddenAmong: le voci riservate che l'attore non vede.
func confHiddenAmong(ctx context.Context, tx pgx.Tx, actor core.Actor, ids []string) ([]string, error) {
	if confBypass(actor) || len(ids) == 0 {
		return nil, nil
	}
	return controlsql.New(tx).ConfHiddenAmong(ctx, controlsql.ConfHiddenAmongParams{Ids: ids, MemberID: actor.MemberID})
}

// typeHiddenAmong: le voci di un tipo che l'attore non legge e in cui non è coinvolto.
func typeHiddenAmong(ctx context.Context, tx pgx.Tx, actor core.Actor, ids []string) ([]string, error) {
	hidden := HiddenTypes(actor)
	if len(hidden) == 0 || len(ids) == 0 {
		return nil, nil
	}
	return fieldsql.New(tx).TypeHiddenAmong(ctx, fieldsql.TypeHiddenAmongParams{
		Ids: ids, Hidden: hidden, MemberID: sqlval.OptionalString(actor.MemberID)})
}

// readableBySpace applica la regola dello spazio: granted sono le voci che lo spazio concede, open quelle per cui
// valgono le regole dell'organizzazione. Le altre (spazio riservato senza un ruolo, elemento inesistente) non si leggono.
func readableBySpace(ctx context.Context, tx pgx.Tx, actor core.Actor, ids []string) (granted, open []string, err error) {
	if actor.Has("*") || len(ids) == 0 {
		return ids, nil, nil
	}
	rows, err := elementsql.New(tx).ElementsSpaceAccess(ctx, elementsql.ElementsSpaceAccessParams{
		Ids: ids, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		r := rightsFrom(actor, row.Restricted, row.Perms)
		switch {
		case r.Read && (row.Restricted || len(row.Perms) > 0):
			granted = append(granted, row.ID)
		case !row.Restricted:
			open = append(open, row.ID)
		}
	}
	return granted, open, nil
}

// readableByUnit: le voci che l'attore legge perché ha element.read sulla loro unità o su un'unità con cui sono
// condivise e, per gli interni, quelle delle unità aperte. Il controllo non dipende dalla persona impostata nella
// transazione, quindi vale anche dove la RLS non restringe.
func readableByUnit(ctx context.Context, tx pgx.Tx, actor core.Actor, ids []string) ([]string, error) {
	if actor.MemberID == "" || len(ids) == 0 {
		return nil, nil
	}
	return elementsql.New(tx).ReadableByUnit(ctx, elementsql.ReadableByUnitParams{
		Ids: ids, Units: actor.Units["element.read"], MemberID: actor.MemberID, Reach: actor.Reach["element.read"]})
}
