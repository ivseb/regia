package audit

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"regia/internal/platform/audit/internal/auditsql"
	"regia/internal/platform/sqlval"
)

// I filtri di SearchFilter restano `any` (nil non filtra) perché i chiamanti li costruiscono da
// parametri facoltativi della richiesta; qui diventano i tipi dei parametri delle query.

func anyString(v any) (*string, error) {
	switch s := v.(type) {
	case nil:
		return nil, nil
	case string:
		return &s, nil
	case *string:
		return s, nil
	}
	return nil, fmt.Errorf("audit: filtro di tipo %T non supportato", v)
}

func anyStrings(v any) ([]string, error) {
	switch s := v.(type) {
	case nil:
		return nil, nil
	case []string:
		return s, nil
	}
	return nil, fmt.Errorf("audit: elenco di tipo %T non supportato", v)
}

func anyTime(v any) (pgtype.Timestamptz, error) {
	switch t := v.(type) {
	case nil:
		return pgtype.Timestamptz{}, nil
	case time.Time:
		return pgtype.Timestamptz{Time: t, Valid: true}, nil
	case *time.Time:
		if t == nil {
			return pgtype.Timestamptz{}, nil
		}
		return pgtype.Timestamptz{Time: *t, Valid: true}, nil
	}
	return pgtype.Timestamptz{}, fmt.Errorf("audit: data di tipo %T non supportata", v)
}

func filterStrings(f SearchFilter) (action, entityType, entity, actor *string, err error) {
	for i, p := range []struct {
		in  any
		out **string
	}{{f.Action, &action}, {f.EntityType, &entityType}, {f.Entity, &entity}, {f.Actor, &actor}} {
		if *p.out, err = anyString(p.in); err != nil {
			return nil, nil, nil, nil, fmt.Errorf("filtro %d: %w", i, err)
		}
	}
	return action, entityType, entity, actor, nil
}

func filterTimes(f SearchFilter) (from, to pgtype.Timestamptz, err error) {
	if from, err = anyTime(f.From); err != nil {
		return from, to, err
	}
	to, err = anyTime(f.To)
	return from, to, err
}

func entries(rows []auditsql.SearchEventsRow) ([]Entry, error) {
	out := make([]Entry, 0, len(rows))
	for _, r := range rows {
		e := Entry{Seq: derefInt64(r.Seq), At: derefTime(r.At), ActorAccountID: r.ActorAccountID, ActorMemberID: r.ActorMemberID,
			Action: sqlval.Deref(r.Action), EntityType: sqlval.Deref(r.EntityType), EntityID: r.EntityID}
		// NULL o `null` lasciano la mappa nil, come la lettura diretta della colonna jsonb.
		if r.Payload != nil {
			if err := json.Unmarshal(r.Payload, &e.Payload); err != nil {
				return nil, err
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// areaEntries: le due funzioni di ricerca restituiscono le stesse colonne, ma sqlc le tipizza separatamente.
func areaEntries(rows []auditsql.SearchAreaEventsRow) ([]Entry, error) {
	same := make([]auditsql.SearchEventsRow, len(rows))
	for i, r := range rows {
		same[i] = auditsql.SearchEventsRow(r)
	}
	return entries(same)
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func derefTime(p *time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	return *p
}
