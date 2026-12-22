package wiki

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/wiki/internal/wikisql"
	"regia/internal/modules/knowledge"
)

// revisions converte le righe lette nelle revisioni da mostrare.
func revisions[R wikisql.PageHistoryRow | wikisql.MemberLogRow | wikisql.PageRevisionRow](rows []R) []Revision {
	return convertAll(rows, func(r R) Revision { return Revision(r) })
}

// History è la storia di una pagina della persona, la più recente prima.
func History(ctx context.Context, tx pgx.Tx, member, id string) ([]Revision, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrNotFound
	}
	rows, err := wikisql.New(tx).PageHistory(ctx, wikisql.PageHistoryParams{PageID: id, Member: member})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return revisions(rows), nil
}

// Log è il registro delle modifiche della wiki della persona, le più recenti prima.
func Log(ctx context.Context, tx pgx.Tx, member string, limit int) ([]Revision, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := wikisql.New(tx).MemberLog(ctx, wikisql.MemberLogParams{Member: member, MaxRows: int64(limit)})
	if err != nil {
		return nil, err
	}
	return revisions(rows), nil
}

// Change è una revisione con il confronto rispetto alla precedente.
type Change struct {
	Revision Revision             `json:"revision"`
	Body     string               `json:"body"`
	Lines    []knowledge.DiffLine `json:"lines"`
	Stats    knowledge.DiffStats  `json:"stats"`
	// TitleFrom: il titolo prima della modifica, se è cambiato.
	TitleFrom string `json:"title_from,omitempty"`
}

// Diff confronta una versione con la precedente.
func Diff(ctx context.Context, tx pgx.Tx, member, id string, version int) (*Change, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrNotFound
	}
	q := wikisql.New(tx)
	rows, err := q.PageRevision(ctx, wikisql.PageRevisionParams{PageID: id, Member: member, Version: version})
	if err != nil {
		return nil, err
	}
	revs := revisions(rows)
	if len(revs) == 0 {
		return nil, ErrNotFound
	}
	cur, err := q.RevisionBody(ctx, wikisql.RevisionBodyParams{PageID: id, Version: version})
	if err != nil {
		return nil, err
	}
	body, deleted := cur.Body, cur.Deleted
	prev, err := q.RevisionSnapshot(ctx, wikisql.RevisionSnapshotParams{PageID: id, Version: version - 1})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	prevTitle, prevBody, prevDeleted := prev.Title, prev.Body, prev.Deleted
	from, to := prevBody, body
	if prevDeleted {
		from = ""
	}
	if deleted {
		to = ""
	}
	c := &Change{Revision: revs[0], Body: body}
	c.Lines, c.Stats = knowledge.Diff(from, to)
	if prevTitle != "" && prevTitle != revs[0].Title {
		c.TitleFrom = prevTitle
	}
	return c, nil
}
