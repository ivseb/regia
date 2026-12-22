package core

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/work/internal/timesql"
)

// I tipi del lavoro vengono dai dati: sono i tipi del modulo «work» (anche quelli creati
// dall'editor), senza lo sprint. Epic e sprint conservano le regole speciali per chiave; tutto
// il resto vale per qualunque tipo del modulo. Un tipo archiviato non è più proposto.

// Segnaposto per workItem: qualunque tipo del lavoro (epic compreso, sprint escluso) o qualunque
// elemento di lavoro (anche senza epic).
const (
	AnyWork = "*work"
	AnyItem = "*item"
)

// WorkItemTypes elenca le chiavi dei tipi del modulo work non archiviati, senza lo sprint (e senza
// l'epic se withEpic è falso): prima i tipi di sistema nel loro ordine, poi gli altri per nome.
func WorkItemTypes(ctx context.Context, tx pgx.Tx, withEpic bool) ([]string, error) {
	return timesql.New(tx).WorkItemTypes(ctx, timesql.WorkItemTypesParams{
		Sprint: TypeSprint, WithEpic: withEpic, Epic: TypeEpic, SystemOrder: []string{TypeEpic, TypeStory, TypeTask, TypeBug}})
}

// TypeArchived dice se il tipo è archiviato (un tipo inesistente conta come archiviato).
func TypeArchived(ctx context.Context, tx pgx.Tx, key string) bool {
	archived, err := timesql.New(tx).TypeArchived(ctx, key)
	return err != nil || archived
}

// ParentTypesOf: i tipi che possono essere genitore. Epic non ha genitori; la story sta sotto un
// epic, il task sotto una story o un bug, il bug sotto un epic o una story; un tipo nuovo sotto un epic.
func ParentTypesOf(key string) []string {
	switch key {
	case TypeEpic:
		return nil
	case TypeStory:
		return []string{TypeEpic}
	case TypeBug:
		return []string{TypeEpic, TypeStory}
	case TypeTask:
		return []string{TypeStory, TypeBug}
	}
	return []string{TypeEpic}
}

// MatchesTypes: l'elemento è di uno dei tipi indicati (chiavi o segnaposto).
func MatchesTypes(ctx context.Context, tx pgx.Tx, typeID, key string, types []string) (bool, error) {
	if slices.Contains(types, key) {
		return true, nil
	}
	if !slices.Contains(types, AnyWork) && !slices.Contains(types, AnyItem) {
		return false, nil
	}
	module, err := timesql.New(tx).TypeModule(ctx, typeID)
	if err != nil {
		return false, err
	}
	if module != "work" || key == TypeSprint {
		return false, nil
	}
	return slices.Contains(types, AnyWork) || key != TypeEpic, nil
}

// ExpandTypes sostituisce i segnaposto con le chiavi correnti, per i messaggi.
func ExpandTypes(ctx context.Context, tx pgx.Tx, types []string) string {
	out := []string{}
	for _, t := range types {
		switch t {
		case AnyWork, AnyItem:
			ks, _ := WorkItemTypes(ctx, tx, t == AnyWork)
			out = append(out, ks...)
		default:
			out = append(out, t)
		}
	}
	return strings.Join(out, ", ")
}
