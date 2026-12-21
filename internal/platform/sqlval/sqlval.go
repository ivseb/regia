// Package sqlval raccoglie le conversioni tra i valori di Go e i parametri o le colonne SQL che
// ammettono NULL, usate da tutti i moduli: una sola versione invece di una copia per pacchetto.
package sqlval

import "strings"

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
