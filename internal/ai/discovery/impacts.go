package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/platform/clip"
)

// ImpactHint è un'applicazione da creare o cambiare trovata in una Discovery, con il motivo. New se si costruisce da zero.
type ImpactHint struct {
	ApplicationID, Reason string
	New                   bool
}

// ProposeImpacts mette le applicazioni fra gli impatti proposti di una richiesta.
func ProposeImpacts(ctx context.Context, tx pgx.Tx, requestID, memberID string, hints []ImpactHint) error {
	q := aisql.New(tx)
	for i, h := range hints {
		kind := "change"
		if h.New {
			kind = "new"
		}
		if err := q.ProposeImpactFromDiscovery(ctx, aisql.ProposeImpactFromDiscoveryParams{RequestID: requestID, ApplicationID: h.ApplicationID,
			Position: int32(i), ChangeKind: kind, Reason: clip.Runes(h.Reason, 1000), CreatedBy: memberID}); err != nil {
			return err
		}
	}
	return nil
}
