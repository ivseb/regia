package process

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
)

// Conversioni dei numeri che arrivano dalla richiesta (versione, priorità) nei tipi a 32 bit delle
// query: un valore fuori intervallo è un errore, non una riga diversa da quella chiesta.

func versionIDByNumber(ctx context.Context, q *processsql.Queries, processID string, number int) (string, error) {
	n, err := sqlval.Int32(number)
	if err != nil {
		return "", err
	}
	return q.ProcessVersionIDByNumber(ctx, processsql.ProcessVersionIDByNumberParams{ProcessID: processID, Number: n})
}

func versionStatusByNumber(ctx context.Context, q *processsql.Queries, processID string, number int) (string, error) {
	n, err := sqlval.Int32(number)
	if err != nil {
		return "", err
	}
	return q.ProcessVersionStatus(ctx, processsql.ProcessVersionStatusParams{ProcessID: processID, Number: n})
}

func versionNotDraftByNumber(ctx context.Context, q *processsql.Queries, processID string, number int) (processsql.ProcessVersionByNumberNotDraftRow, error) {
	n, err := sqlval.Int32(number)
	if err != nil {
		return processsql.ProcessVersionByNumberNotDraftRow{}, err
	}
	return q.ProcessVersionByNumberNotDraft(ctx, processsql.ProcessVersionByNumberNotDraftParams{ProcessID: processID, Number: n})
}

// newProcessPriority è la priorità di un processo nuovo: quella chiesta oppure la prima libera.
func (s *Service) newProcessPriority(ctx context.Context, tx pgx.Tx, typeID, when string, given *int) (int32, error) {
	if given != nil {
		return sqlval.Int32(*given)
	}
	n, err := defaultPriority(ctx, tx, typeID, when)
	if err != nil {
		return 0, err
	}
	return sqlval.Int32(n)
}

// int32List converte un elenco di interi della richiesta nelle colonne a 32 bit.
func int32List(in []int) ([]int32, error) {
	out := make([]int32, len(in))
	for i, v := range in {
		n, err := sqlval.Int32(v)
		if err != nil {
			return nil, err
		}
		out[i] = n
	}
	return out, nil
}

func lockVersionByNumber(ctx context.Context, q *elementsql.Queries, processID string, number int) (elementsql.LockVersionByNumberRow, error) {
	n, err := sqlval.Int32(number)
	if err != nil {
		return elementsql.LockVersionByNumberRow{}, err
	}
	return q.LockVersionByNumber(ctx, elementsql.LockVersionByNumberParams{ProcessID: processID, Number: n})
}

// guidePosition è la posizione chiesta per una guida oppure la prima dopo le esistenti.
func guidePosition(ctx context.Context, q *elementsql.Queries, processID string, given *int) (int32, error) {
	if given != nil {
		return sqlval.Int32(*given)
	}
	return q.NextGuidePosition(ctx, processID)
}
