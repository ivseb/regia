package shared

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"regia/internal/platform/i18n"
	"regia/internal/platform/strictjson"
)

type patchKey struct{}

// PatchState distingue un campo omesso da un valore esplicito, compreso null, durante un aggiornamento parziale.
type PatchState uint8

// PatchAbsent indica che il client ha omesso il campo e il valore esistente va conservato.
const (
	PatchAbsent PatchState = iota
	PatchNull
	PatchValue
)

// decodeBody conserva la presenza dei campi del PATCH senza trattenere il corpo
// nella richiesta. I puntatori da soli confondono null con un campo assente.
func decodeBody(r *http.Request, body io.Reader, dst any) error {
	if r.Method != http.MethodPatch {
		return strictjson.Decode(body, dst)
	}
	fields, err := strictjson.DecodePatch(body, dst)
	switch {
	case errors.Is(err, strictjson.ErrObject):
		return errors.New(i18n.Tc(r.Context(), "request.patch.object"))
	case errors.Is(err, strictjson.ErrDuplicate):
		return errors.New(i18n.Tc(r.Context(), "request.patch.duplicate"))
	case err != nil:
		return err
	}
	*r = *r.WithContext(context.WithValue(r.Context(), patchKey{}, fields))
	return nil
}

// PatchField ricava dal contesto lo stato del campo decodificato senza distinguere maiuscole e minuscole.
func PatchField(r *http.Request, name string) PatchState {
	fields, _ := r.Context().Value(patchKey{}).(strictjson.Patch)
	isNull, present := fields[strings.ToLower(name)]
	if !present {
		return PatchAbsent
	}
	if isNull {
		return PatchNull
	}
	return PatchValue
}
