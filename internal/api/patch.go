package api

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
type patchState uint8

const (
	patchAbsent patchState = iota
	patchNull
	patchValue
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

func patchField(r *http.Request, name string) patchState {
	fields, _ := r.Context().Value(patchKey{}).(strictjson.Patch)
	isNull, present := fields[strings.ToLower(name)]
	if !present {
		return patchAbsent
	}
	if isNull {
		return patchNull
	}
	return patchValue
}
