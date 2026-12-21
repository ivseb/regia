package demand

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/demand/internal/requestsql"
)

// PathImpact è un impatto mostrato nel percorso della richiesta.
type PathImpact struct {
	Key           string `json:"key"`
	Title         string `json:"title"`
	Application   string `json:"application"`
	Team          string `json:"team"`
	State         string `json:"state"`
	StateCategory string `json:"state_category"`
	Current       bool   `json:"current,omitempty"`
}

// PathImpacts elenca gli impatti per team: per una richiesta tutti quelli non annullati, nell'ordine di priorità
// delle aree se è stato dato; per un impatto, lui solo. Current segna l'elemento da cui si guarda.
func PathImpacts(ctx context.Context, tx pgx.Tx, elementID string, isRequest bool) ([]PathImpact, error) {
	rows, err := requestsql.New(tx).ListPathImpacts(ctx, requestsql.ListPathImpactsParams{
		ElementID: elementID, IsRequest: isRequest,
	})
	if err != nil {
		return nil, err
	}
	impacts := make([]PathImpact, len(rows))
	for i, row := range rows {
		impacts[i] = PathImpact{
			Key: row.Key, Title: row.Title, Application: row.Application, Team: row.Team,
			State: row.State, StateCategory: row.StateCategory, Current: row.ID == elementID,
		}
	}
	return impacts, nil
}

// AwaitedImpact è un impatto aperto di una richiesta, ancora senza stima, con il referente da avvisare.
type AwaitedImpact struct {
	ID, Key, Application, Team string
	MemberID, Who              string
	// Nudged: il referente è già stato avvisato di recente.
	Nudged bool
}

// AwaitedImpacts legge gli impatti aperti della richiesta senza stima, con il team e il referente (quello indicato
// sull'impatto o, in mancanza, il responsabile del team). nudgeKind e nudgeEvent riconoscono l'avviso già mandato,
// valido per nudgeAgainSecs secondi.
func AwaitedImpacts(ctx context.Context, tx pgx.Tx, requestID, nudgeKind, nudgeEvent string, nudgeAgainSecs float64) ([]AwaitedImpact, error) {
	rows, err := requestsql.New(tx).ListAwaitedImpacts(ctx, requestsql.ListAwaitedImpactsParams{
		RequestID: requestID, NudgeKind: nudgeKind, NudgeEvent: nudgeEvent, NudgeAgainSecs: nudgeAgainSecs,
	})
	if err != nil {
		return nil, err
	}
	impacts := make([]AwaitedImpact, len(rows))
	for i, row := range rows {
		impacts[i] = AwaitedImpact(row)
	}
	return impacts, nil
}
