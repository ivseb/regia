package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// CommonFacts elenca i fatti presenti in tutti i tipi indicati (quelli che esistono nel tenant): per le
// politiche di «Chi approva» che non valgono per un tipo solo (budget, trasferimenti), dove la condizione
// libera si scrive con i dati che ogni elemento coinvolto ha, qualunque sia il suo tipo. Il nome e i valori
// d'esempio sono quelli del primo tipo; senza tipi esistenti l'elenco è vuoto.
func (s *Service) CommonFacts(ctx context.Context, tx pgx.Tx, actor Actor, typeKeys []string) ([]FactInfo, error) {
	rows, err := tx.Query(ctx, `select key, name from roles where 'object' = any(scopes) order by name`)
	if err != nil {
		return nil, err
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByPos[NamedKey])
	if err != nil {
		return nil, err
	}
	var common []FactInfo
	first := true
	for _, key := range typeKeys {
		t, err := LoadType(ctx, tx, key)
		if err != nil {
			if err == ErrNotFound {
				continue
			}
			return nil, err
		}
		facts, _, err := s.availableFacts(ctx, tx, actor, t, roles)
		if err != nil {
			return nil, err
		}
		if first {
			common, first = facts, false
			continue
		}
		have := map[string]bool{}
		for _, f := range facts {
			have[f.Key] = true
		}
		kept := common[:0:0]
		for _, f := range common {
			if have[f.Key] {
				kept = append(kept, f)
			}
		}
		common = kept
	}
	if common == nil {
		common = []FactInfo{}
	}
	return common, nil
}
