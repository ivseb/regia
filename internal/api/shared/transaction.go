package shared

import (
	"encoding/json"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// TenantJSON esegue fn nel tenant e risponde con il risultato in JSON.
func TenantJSON[T any](s *State, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	var out T
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	WriteJSON(w, status, out)
}

// TenantRawJSON conserva il JSON prodotto dalla query senza deserializzarlo.
// T descrive il contenuto per OpenAPI e per le prove del contratto.
func TenantRawJSON[T any](s *State, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (json.RawMessage, error)) {
	TenantJSON(s, w, r, p, readOnly, status, fn)
}
