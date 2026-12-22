// Package sqlval raccoglie le conversioni tra i valori di Go e i parametri o le colonne SQL che
// ammettono NULL, usate da tutti i moduli: una sola versione invece di una copia per pacchetto.
package sqlval

import (
	"fmt"
	"math"
	"strings"
)

// Nullable passa NULL al database al posto della stringa vuota.
func Nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// NullableTrim passa NULL anche per una stringa fatta solo di spazi; il valore, se c'è, resta com'è.
func NullableTrim(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

// Deref legge una colonna che ammette NULL: NULL diventa la stringa vuota.
func Deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// OptionalString rappresenta una stringa vuota come NULL nei parametri tipizzati.
func OptionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Int32 converte un intero in int32 per un parametro di query e rifiuta i valori fuori intervallo: la
// conversione diretta farebbe il giro in silenzio e la query agirebbe su un altro valore.
func Int32(v int) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("sqlval: %d fuori dall'intervallo di un intero a 32 bit", v)
	}
	return int32(v), nil
}

// Int16 è Int32 per le colonne smallint.
func Int16(v int) (int16, error) {
	if v < math.MinInt16 || v > math.MaxInt16 {
		return 0, fmt.Errorf("sqlval: %d fuori dall'intervallo di un intero a 16 bit", v)
	}
	return int16(v), nil
}
