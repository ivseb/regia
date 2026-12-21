// Package strictjson legge un solo valore JSON con i campi dichiarati dal destinatario.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// ErrTrailing distingue un secondo valore dai problemi di sintassi del primo.
var ErrTrailing = errors.New("JSON: trailing data")

func Decode(r io.Reader, dst any) error {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	err := dec.Decode(&struct{}{})
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	return ErrTrailing
}

func Unmarshal(raw []byte, dst any) error {
	return Decode(bytes.NewReader(raw), dst)
}
