package core

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/platform/sqlval"
)

// Ordinamento manuale con indice frazionario (elements.rank): stringhe di cifre in base 36
// confrontate byte per byte (collate "C"). Tra due chiavi qualsiasi ce n'è sempre un'altra,
// quindi spostare una card scrive una sola riga. Le chiavi non finiscono mai con "0".

const rankDigits = "0123456789abcdefghijklmnopqrstuvwxyz"

// maxRankLen: oltre questa lunghezza (molti inserimenti nello stesso punto) si ridistribuiscono
// le chiavi dello spazio a passo costante.
const maxRankLen = 40

func digitOf(c byte) int { return strings.IndexByte(rankDigits, c) }

// RankBetween restituisce una chiave strettamente compresa tra a e b. a vuota = inizio,
// b vuota = fine. Con a >= b (dati incoerenti) restituisce una chiave subito dopo a.
func RankBetween(a, b string) string {
	if b != "" && a >= b {
		b = ""
	}
	return midpoint(a, b)
}

// midpoint: algoritmo delle chiavi frazionarie (come le cifre dopo la virgola).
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

// spreadRanks genera n chiavi crescenti a passo costante, tutte maggiori di after (vuota =
// dall'inizio) e senza limite superiore: servono a riempire o ridistribuire uno spazio.
func spreadRanks(after string, n int) []string {
	if n <= 0 {
		return nil
	}
	width := 1
	for math.Pow(36, float64(width)) < float64(n+1)*4 {
		width++
	}
	total := math.Pow(36, float64(width))
	step := total / float64(n+1)
	out := make([]string, n)
	for i := range n {
		v := int64(step * float64(i+1))
		s := strings.Repeat("0", width)
		buf := []byte(s)
		for p := width - 1; p >= 0 && v > 0; p-- {
			buf[p] = rankDigits[v%36]
			v /= 36
		}
		// La "i" finale evita lo zero in coda e lascia spazio per inserire prima e dopo.
		out[i] = after + string(buf) + "i"
	}
	return out
}

// FillRanksIn dà una chiave agli elementi dello spazio che non ce l'hanno (creati da altre
// parti dell'applicazione), in coda e nell'ordine di numero.
func FillRanksIn(ctx context.Context, tx pgx.Tx, spaceID string) error {
	q := boardsql.New(tx)
	ids, err := q.UnrankedElements(ctx, spaceID)
	if err != nil || len(ids) == 0 {
		return err
	}
	last, err := q.MaxRank(ctx, spaceID)
	if err != nil {
		return err
	}
	keys := spreadRanks(sqlval.Deref(last), len(ids))
	return q.AssignRanks(ctx, boardsql.AssignRanksParams{Ids: ids, Ranks: keys})
}

// rebalance ridistribuisce tutte le chiavi dello spazio a passo costante, mantenendo l'ordine.
func rebalance(ctx context.Context, tx pgx.Tx, spaceID string) error {
	q := boardsql.New(tx)
	ids, err := q.RankedElements(ctx, spaceID)
	if err != nil {
		return err
	}
	return q.AssignRanks(ctx, boardsql.AssignRanksParams{Ids: ids, Ranks: spreadRanks("", len(ids))})
}

// lastRank è la chiave per un elemento nuovo in fondo allo spazio.
func lastRank(ctx context.Context, tx pgx.Tx, spaceID string) (string, error) {
	last, err := boardsql.New(tx).MaxRank(ctx, spaceID)
	if err != nil {
		return "", err
	}
	return RankBetween(sqlval.Deref(last), ""), nil
}

// rankOf legge la chiave di un elemento dello spazio ("" se non c'è).
func rankOf(ctx context.Context, tx pgx.Tx, spaceID, id string) (string, bool, error) {
	r, err := boardsql.New(tx).RankOf(ctx, boardsql.RankOfParams{ID: id, SpaceID: spaceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return sqlval.Deref(r), true, err
}

// anchorRank legge la chiave dell'elemento di riferimento ("" se non indicato); se manca nello spazio è un errore sul campo.
func anchorRank(ctx context.Context, tx pgx.Tx, spaceID, id, field string) (string, error) {
	if id == "" {
		return "", nil
	}
	r, ok, err := rankOf(ctx, tx, spaceID, id)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", engine.NotFound(field, "element", "elemento di riferimento non trovato nello spazio")
	}
	return r, nil
}

// PlaceBetween calcola la chiave di el tra after e before (id di elementi dello stesso
// spazio, vuoti = inizio o fine) e la scrive. Gli elementi della board e del backlog sono
// filtrati: i vicini visti dall'utente non sono per forza consecutivi nello spazio, ma la
// chiave nuova sta comunque tra i due, quindi l'ordine visto resta quello voluto.
func PlaceBetween(ctx context.Context, tx pgx.Tx, spaceID, elementID, after, before string) (string, error) {
	if err := FillRanksIn(ctx, tx, spaceID); err != nil {
		return "", err
	}
	q := boardsql.New(tx)
	a, err := anchorRank(ctx, tx, spaceID, after, "after")
	if err != nil {
		return "", err
	}
	b, err := anchorRank(ctx, tx, spaceID, before, "before")
	if err != nil {
		return "", err
	}
	switch {
	case after != "" && before == "":
		// In fondo alla lista vista: subito dopo "after" nello spazio (prima del successivo).
		if b, err = rankNext(ctx, q, spaceID, a, elementID); err != nil {
			return "", err
		}
	case after == "" && before != "":
		prev, err := q.RankBefore(ctx, boardsql.RankBeforeParams{SpaceID: spaceID, BeforeRank: b, ElementID: elementID})
		if err != nil {
			return "", err
		}
		a = sqlval.Deref(prev)
	case after == "" && before == "":
		return placeLast(ctx, tx, q, spaceID, elementID)
	}
	if b != "" && a >= b {
		// Vicini incoerenti (filtri diversi): dopo "after".
		if b, err = rankNext(ctx, q, spaceID, a, elementID); err != nil {
			return "", err
		}
	}
	r := RankBetween(a, b)
	if len(r) > maxRankLen {
		if err := rebalance(ctx, tx, spaceID); err != nil {
			return "", err
		}
		return PlaceBetween(ctx, tx, spaceID, elementID, after, before)
	}
	n, err := q.SetRankInSpace(ctx, boardsql.SetRankInSpaceParams{ID: elementID, SpaceID: spaceID, Rank: r})
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", fmt.Errorf("elemento %s non nello spazio", elementID)
	}
	return r, nil
}

// placeLast mette l'elemento in fondo all'ordine dello spazio.
func placeLast(ctx context.Context, tx pgx.Tx, q *boardsql.Queries, spaceID, elementID string) (string, error) {
	r, err := lastRank(ctx, tx, spaceID)
	if err != nil {
		return "", err
	}
	if err := q.SetRank(ctx, boardsql.SetRankParams{ID: elementID, Rank: r}); err != nil {
		return "", err
	}
	return r, nil
}

// rankNext è la chiave del primo elemento dello spazio che segue a (escluso elementID), vuota se non c'è.
func rankNext(ctx context.Context, q *boardsql.Queries, spaceID, a, elementID string) (string, error) {
	next, err := q.RankAfter(ctx, boardsql.RankAfterParams{SpaceID: spaceID, AfterRank: a, ElementID: elementID})
	if err != nil {
		return "", err
	}
	return sqlval.Deref(next), nil
}
