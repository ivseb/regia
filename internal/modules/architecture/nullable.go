package architecture

import (
	"strings"
	"time"

	"regia/internal/platform/sqlval"
)

// optionalNonBlank passa NULL per una stringa vuota o di soli spazi; il valore, se c'è, resta com'è.
func optionalNonBlank(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

// dayOf rappresenta una data letta dal database come Day; NULL resta nil.
func dayOf(t *time.Time) *Day {
	if t == nil {
		return nil
	}
	return &Day{*t}
}

// intPtr converte un intero a 32 bit letto dal database nel tipo usato dalle risposte.
func intPtr(p *int32) *int {
	if p == nil {
		return nil
	}
	n := int(*p)
	return &n
}

// int32Ptr converte un intero della richiesta nel tipo dei parametri.
func int32Ptr(p *int) *int32 {
	if p == nil {
		return nil
	}
	n := int32(*p)
	return &n
}

// checkedInt32Ptr è int32Ptr per i valori dell'utente: fuori dall'intervallo di un int4 dà errore,
// come prima faceva il database, invece di salvare un altro numero.
func checkedInt32Ptr(p *int) (*int32, error) {
	if p == nil {
		return nil, nil
	}
	n, err := sqlval.Int32(*p)
	if err != nil {
		return nil, err
	}
	return &n, nil
}
