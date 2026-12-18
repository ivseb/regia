package approval

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Nomi leggibili negli errori di approvazione (verifica di usabilità, G4): mai una chiave tecnica
// come «business_owner» o «steering» davanti a chi chiede l'approvazione.

// bodyKinds sono i tipi di organo del pacchetto di partenza (gli stessi di governance.Kinds, che
// importa questo pacchetto: qui si ripetono per non creare un ciclo).
var bodyKinds = map[string]string{
	"investment_committee": "Comitato investimenti",
	"steering":             "Steering committee",
	"architecture_board":   "Board architetturale",
	"cab":                  "Change advisory board",
	"cab_emergency":        "CAB ristretto",
	"other":                "Altro organo",
}

func bodyKindName(kind string) string {
	if n, ok := bodyKinds[kind]; ok {
		return n
	}
	return kind
}

// roleDisplayName è il nome del ruolo sulla richiesta («Business owner»), o la chiave se non c'è.
func roleDisplayName(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select name from stakeholder_roles where key = $1`, key).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) || name == "" {
		return key, nil
	}
	return name, err
}
