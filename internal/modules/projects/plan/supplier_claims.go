package plan

import (
	"encoding/json"
	"math"
)

// ClaimRow è un SAL accettato, per il calcolo dell'avanzamento.
type ClaimRow struct {
	Percent *float64
	Amount  *int64
}

// ClaimValues restituisce, SAL per SAL (in ordine di numero), l'avanzamento che quel SAL porta:
// la percentuale dichiarata, oppure gli importi accettati fin lì sul valore del contratto.
// Senza percentuale né contratto il SAL non dice nulla (nil).
func ClaimValues(claims []ClaimRow, contract *int64) []*float64 {
	out := make([]*float64, len(claims))
	var cum int64
	for i, c := range claims {
		if c.Amount != nil {
			cum += *c.Amount
		}
		switch {
		case c.Percent != nil:
			v := *c.Percent
			out[i] = &v
		case contract != nil && *contract > 0:
			v := math.Min(100, Round1(float64(cum)*100/float64(*contract)))
			out[i] = &v
		}
	}
	return out
}

// ClaimProgress è l'avanzamento dai SAL accettati: il valore dell'ultimo che ne porta uno.
func ClaimProgress(claims []ClaimRow, contract *int64) *float64 {
	vals := ClaimValues(claims, contract)
	for i := len(vals) - 1; i >= 0; i-- {
		if vals[i] != nil {
			return vals[i]
		}
	}
	return nil
}

// ProgressFromClaims calcola l'avanzamento dai SAL accettati (JSON dell'elenco) sul valore del contratto.
func ProgressFromClaims(data []byte, contract *int64) (*float64, error) {
	var claims []ClaimRow
	if err := json.Unmarshal(data, &claims); err != nil {
		return nil, err
	}
	return ClaimProgress(claims, contract), nil
}
