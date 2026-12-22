package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Patch separa i campi assenti da quelli esplicitamente null. Un valore
// presente e diverso da null rimane tale anche se vale false, 0 o "".
type Patch map[string]bool

var (
	// ErrObject: il JSON non è un oggetto, mentre una modifica parziale richiede un oggetto.
	ErrObject = errors.New("JSON: expected object")
	// ErrDuplicate: una chiave compare due volte nello stesso oggetto.
	ErrDuplicate = errors.New("JSON: duplicate key")
)

// DecodePatch riceve dal chiamante un lettore già limitato in dimensioni.
func DecodePatch(body io.Reader, dst any) (Patch, error) {
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	if err := Unmarshal(raw, dst); err != nil {
		return nil, err
	}
	// La prima lettura ha già verificato la sintassi. Leggere i nomi in ordine
	// evita che una chiave ripetuta nasconda il primo valore nella mappa.
	dec := json.NewDecoder(bytes.NewReader(raw))
	first, err := dec.Token()
	if err != nil || first != json.Delim('{') {
		return nil, ErrObject
	}
	fields := Patch{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name := strings.ToLower(key.(string))
		if _, ok := fields[name]; ok {
			return nil, ErrDuplicate
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		fields[name] = bytes.Equal(value, []byte("null"))
	}
	return fields, nil
}
