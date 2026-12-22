package reviews

import "time"

// convertRows traduce le righe lette dal database nei tipi del modulo; l'elenco non è mai nil,
// perché nel JSON una lista vuota resta «[]».
func convertRows[In, Out any](rows []In, conv func(In) Out) []Out {
	out := make([]Out, len(rows))
	for i, r := range rows {
		out[i] = conv(r)
	}
	return out
}

// timeOf legge un istante che la query garantisce pieno ma che sqlc tipizza come puntatore.
func timeOf(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
