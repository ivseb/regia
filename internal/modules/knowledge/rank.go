package knowledge

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/sqlval"
)

// Ordinamento manuale delle pagine tra fratelli con indice frazionario (elements.rank, base 36,
// confronto "C"), come board e backlog del work management: spostare una pagina scrive una riga.

const rankDigits = "0123456789abcdefghijklmnopqrstuvwxyz"

func digitOf(c byte) int { return strings.IndexByte(rankDigits, c) }

// rankBetween restituisce una chiave strettamente compresa tra a e b (vuote = estremi).
func rankBetween(a, b string) string {
	if b != "" && a >= b {
		b = ""
	}
	return midpoint(a, b)
}

func midpoint(a, b string) string {
	if b != "" {
		n := 0
		for n < len(b) {
			ca := byte('0')
			if n < len(a) {
				ca = a[n]
			}
			if ca != b[n] {
				break
			}
			n++
		}
		if n > 0 {
			ra := ""
			if n < len(a) {
				ra = a[n:]
			}
			return b[:n] + midpoint(ra, b[n:])
		}
	}
	da := 0
	if a != "" {
		da = digitOf(a[0])
	}
	db := len(rankDigits)
	if b != "" {
		db = digitOf(b[0])
	}
	if db-da > 1 {
		return string(rankDigits[(da+db+1)/2])
	}
	if b != "" && len(b) > 1 {
		return b[:1]
	}
	ra := ""
	if len(a) > 1 {
		ra = a[1:]
	}
	return string(rankDigits[da]) + midpoint(ra, "")
}

// placeAmong calcola il rank della pagina id tra i figli di parentID: dopo after, prima di
// before, oppure in fondo. after e before sono chiavi o id di pagine sorelle.
func placeAmong(ctx context.Context, tx pgx.Tx, spaceID, id, parentID, after, before string) (string, error) {
	q := knowledgesql.New(tx)
	parent := sqlval.OptionalString(parentID)
	sibling := func(ref string) (string, error) {
		r, err := q.SiblingRank(ctx, knowledgesql.SiblingRankParams{SpaceID: spaceID, ParentID: parent, ID: id, Ref: ref})
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.InvalidCode("validation.knowledge.position_reference", "position", "la pagina di riferimento non è tra le sorelle")
		}
		return sqlval.Deref(r), err
	}
	// Il rank vicino, nel verso indicato: nessuna riga vale «nessun vicino».
	neighbour := func(next func() (*string, error)) (string, error) {
		r, err := next()
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return sqlval.Deref(r), err
	}
	var a, b string
	var err error
	switch {
	case after != "":
		if a, err = sibling(after); err != nil {
			return "", err
		}
		if a != "" {
			b, err = neighbour(func() (*string, error) {
				return q.RankAfter(ctx, knowledgesql.RankAfterParams{SpaceID: spaceID, ParentID: parent, ID: id, FromRank: a})
			})
		}
	case before != "":
		if b, err = sibling(before); err != nil {
			return "", err
		}
		if b != "" {
			a, err = neighbour(func() (*string, error) {
				return q.RankBefore(ctx, knowledgesql.RankBeforeParams{SpaceID: spaceID, ParentID: parent, ID: id, FromRank: b})
			})
		}
	default:
		a, err = neighbour(func() (*string, error) {
			return q.LastRank(ctx, knowledgesql.LastRankParams{SpaceID: spaceID, ParentID: parent, ID: id})
		})
	}
	if err != nil {
		return "", err
	}
	return rankBetween(a, b), nil
}
