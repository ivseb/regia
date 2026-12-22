package facts

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/visibility"
)

// CommonFacts elenca i fatti presenti in tutti i tipi indicati (quelli che esistono nel tenant): per le
// politiche di «Chi approva» che non valgono per un tipo solo (budget, trasferimenti), dove la condizione
// libera si scrive con i dati che ogni elemento coinvolto ha, qualunque sia il suo tipo. Il nome e i valori
// d'esempio sono quelli del primo tipo; senza tipi esistenti l'elenco è vuoto.
func (s *Service) CommonFacts(ctx context.Context, tx pgx.Tx, actor core.Actor, typeKeys []string) ([]core.FactInfo, error) {
	roles, err := visibility.ObjectRoles(ctx, tx)
	if err != nil {
		return nil, err
	}
	var common []core.FactInfo
	first := true
	for _, key := range typeKeys {
		t, err := core.LoadType(ctx, tx, key)
		if err != nil {
			if err == core.ErrNotFound {
				continue
			}
			return nil, err
		}
		facts, _, err := s.AvailableFacts(ctx, tx, actor, t, roles)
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
		common = []core.FactInfo{}
	}
	return common, nil
}
