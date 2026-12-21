package processes

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// restoreProcessVersion: POST /api/v1/processes/{ref}/versions/{number}/restore {replace}
// «Riporta la vN in bozza» (docs/development/restore-version.md): copia la definizione della
// versione nella bozza con SaveDraft; non pubblica. Con una bozza già aperta serve replace=true.
func (s *Server) restoreProcessVersion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || n < 1 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid", "numero di versione non valido")
		return
	}
	var in struct {
		Replace bool `json:"replace"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ProcessInfo
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.RestoreVersionToDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), n, in.Replace)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}
