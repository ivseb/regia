package configuration

import (
	"errors"
	"net/http"

	"regia/internal/api/shared"
	"regia/internal/engine"
)

// ProblemsError risponde 422 con l'elenco dei problemi della definizione.
func (s *Server) ProblemsError(w http.ResponseWriter, r *http.Request, err error, problems []engine.Problem) {
	var ve *engine.ValidationError
	if len(problems) == 0 || !errors.As(err, &ve) {
		s.EngineError(w, r, err)
		return
	}
	code := "validation"
	if ve.Code != "" {
		code = ve.Code
	}
	shared.WriteProblemDetails(w, r, shared.Problem{Status: http.StatusUnprocessableEntity, Detail: ve.Error(), Code: code, Field: ve.Field, Problems: problems})
}
