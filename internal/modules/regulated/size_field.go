package regulated

import (
	"errors"

	"regia/internal/engine"
)

// SizeFieldKey è la chiave del campo «Dimensione del progetto» (starter/fields.json).
const SizeFieldKey = "dimensione_progetto"

// SizeField restituisce il campo «Dimensione del progetto» come lo porta il processo regolato: stessa chiave e
// stessi valori per i modelli che lo garantiscono senza applicare tutto il regolato (demandprogetto).
func SizeField() (*engine.FieldsBundle, error) {
	raw, err := readFile("fields.json")
	if err != nil {
		return nil, err
	}
	fb, err := engine.ParseFieldsBundle(raw)
	if err != nil {
		return nil, err
	}
	for _, f := range fb.Fields {
		if f.Key == SizeFieldKey {
			out := *fb
			out.Fields = []engine.BundleField{f}
			return &out, nil
		}
	}
	return nil, errors.New("campi del processo regolato: manca " + SizeFieldKey)
}
