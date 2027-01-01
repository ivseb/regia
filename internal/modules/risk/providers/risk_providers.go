package providers

import (
	"context"
	"strings"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
)

// trimPtr toglie gli spazi a un testo facoltativo: nil resta nil (il campo non cambia).
func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	return &v
}

// saveRecoveryMinutes scrive RTO e RPO del contratto, solo quelli presenti nella richiesta (null li cancella).
func saveRecoveryMinutes(ctx context.Context, q *risksql.Queries, id string, in ContractInput) error {
	if err := saveMinutes("rto_minutes", in.RTOMinutes, func(v *int32) error {
		return q.SetContractRTO(ctx, risksql.SetContractRTOParams{ID: id, RtoMinutes: v})
	}); err != nil {
		return err
	}
	return saveMinutes("rpo_minutes", in.RPOMinutes, func(v *int32) error {
		return q.SetContractRPO(ctx, risksql.SetContractRPOParams{ID: id, RpoMinutes: v})
	})
}

func saveMinutes(col string, o optMinutes, set func(*int32) error) error {
	if !o.Set {
		return nil
	}
	if o.V != nil && (*o.V < 0 || *o.V > 5256000) {
		return engine.OutOfRange(col, 0, 5256000, "minuti fuori intervallo")
	}
	return set(core.ConvertPtr[int, int32](o.V))
}

// contractSaved è il dato scritto nella storia del fornitore quando si salva un contratto.
type contractSaved struct {
	Contract  string `json:"contract"`
	Reference string `json:"reference"`
}

// contractRef è il dato scritto nella storia del fornitore quando si cancella un contratto.
type contractRef struct {
	Reference string `json:"reference"`
}

// contractProvider è il payload del registro per le azioni sul contratto.
type contractProvider struct {
	Provider string `json:"provider"`
}

// contractDeleted è il payload del registro quando si cancella un contratto: il riferimento resta leggibile anche dopo.
type contractDeleted struct {
	contractProvider
	contractRef
}

// registerExported è il payload del registro all'esportazione del registro delle informazioni.
type registerExported struct {
	Columns   int    `json:"columns"`
	Providers int    `json:"providers"`
	Entities  int    `json:"entities"`
	Grain     string `json:"grain"`
}

// ContractExpiring è il dato della notifica di un contratto in scadenza.
type ContractExpiring struct {
	Event    string `json:"event"`
	Contract string `json:"contract"`
	Provider string `json:"provider"`
	EndDate  string `json:"end_date"`
}
