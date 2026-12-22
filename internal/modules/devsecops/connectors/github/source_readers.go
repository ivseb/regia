package github

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
)

// SourceReader è un membro o un gruppo (Kind) delegato a leggere il codice di una sorgente.
type SourceReader struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// ReaderCandidates cerca membri e gruppi da delegare; con meno di due caratteri (spazi esclusi) restituisce una lista vuota, non nil.
func ReaderCandidates(ctx context.Context, tx pgx.Tx, query string) ([]SourceReader, error) {
	if len([]rune(strings.TrimSpace(query))) < 2 {
		return []SourceReader{}, nil
	}
	rows, err := githubsql.New(tx).ReaderCandidates(ctx, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	out := make([]SourceReader, len(rows))
	for i, r := range rows {
		out[i] = SourceReader{Kind: r.Kind, ID: r.ID, Name: r.Name}
	}
	return out, nil
}

func loadReaders(ctx context.Context, tx pgx.Tx, app string, byName map[string][]SourceReader) error {
	rows, err := githubsql.New(tx).SourceReaders(ctx, app)
	if err != nil {
		return err
	}
	for _, r := range rows {
		byName[r.Source] = append(byName[r.Source], SourceReader{Kind: r.Kind, ID: r.ID, Name: r.Name})
	}
	return nil
}

// La revisione della sorgente è già stata verificata e bloccata nella stessa transazione.
// La disattivazione azzera le deleghe per evitare riattivazioni accidentali.
func saveReaders(ctx context.Context, tx pgx.Tx, name string, in SourceChange) error {
	if in.Remove || in.Enabled && in.Readers == nil {
		return nil
	}
	if len(in.Readers) > 100 {
		return engine.TooLong("readers", 100, "readers")
	}
	q := githubsql.New(tx)
	if err := q.DeleteSourceReaders(ctx, name); err != nil {
		return err
	}
	if !in.Enabled || len(in.Readers) == 0 {
		return nil
	}
	var members, groups []string
	for _, r := range in.Readers {
		if !engine.IsUUID(r.ID) {
			return engine.ErrNotFound
		}
		switch r.Kind {
		case "member":
			members = append(members, r.ID)
		case "group":
			groups = append(groups, r.ID)
		default:
			return engine.ErrNotFound
		}
	}
	n, err := q.InsertSourceReaders(ctx, githubsql.InsertSourceReadersParams{Source: name, Members: members, Groups: groups})
	if err != nil {
		return err
	}
	if n != int64(len(in.Readers)) {
		return engine.ErrConflict
	}
	return nil
}
