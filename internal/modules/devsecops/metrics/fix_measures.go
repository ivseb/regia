package metrics

import (
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/sqlval"
)

// fixMeasureCount porta un conteggio di prove, arrivato dal correttore come numero decimale,
// in una colonna a 32 bit: un valore fuori intervallo è un errore, come quando lo rifiutava il database.
func fixMeasureCount(v *float64) (*int32, error) {
	if v == nil {
		return nil, nil
	}
	n, err := sqlval.Int32(int(*v))
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// fixCodeCounts porta file e righe di codice cambiate (mai negativi) nelle colonne a 32 bit.
func fixCodeCounts(c *contract.FixCode) (files, lines *int32, err error) {
	if c == nil {
		return nil, nil, nil
	}
	f, err := sqlval.Int32(max(c.Files, 0))
	if err != nil {
		return nil, nil, err
	}
	l, err := sqlval.Int32(max(c.Lines, 0))
	if err != nil {
		return nil, nil, err
	}
	return &f, &l, nil
}
