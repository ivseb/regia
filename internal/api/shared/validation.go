package shared

import (
	"net/http"
)

// ValidationProblem restituisce un errore 422 indicando al client il campo da correggere.
func ValidationProblem(w http.ResponseWriter, r *http.Request, field, msg string) {
	ProblemField(w, r, http.StatusUnprocessableEntity, "validation", msg, field)
}
