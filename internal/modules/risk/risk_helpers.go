package risk

import "strings"

// OptionalTrim passa NULL per una stringa vuota o fatta solo di spazi; il valore, se c'è, resta com'è.
func OptionalTrim(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

// Refs trasforma le righe di una query di collegamento nella lista di elementi collegati, che per
// il JSON resta non nulla.
func Refs[T ~struct {
	ID       string
	Key      string
	Title    string
	Type     string
	TypeName string
	State    string
	StateCat string
	Critical bool
}](rows []T, err error) ([]Ref, error) {
	out := make([]Ref, len(rows))
	for i, r := range rows {
		out[i] = Ref(r)
	}
	return out, err
}

// ConvertPtr converte un puntatore a numero da un tipo intero all'altro (colonne int4 e interi di Go).
func ConvertPtr[A, B ~int | ~int32](p *A) *B {
	if p == nil {
		return nil
	}
	v := B(*p)
	return &v
}
