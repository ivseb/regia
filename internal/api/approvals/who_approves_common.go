package approvals

import (
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Dati comuni a più tipi per la condizione libera di «Chi approva» senza tipo unico (budget, trasferimenti):
//
//	GET /api/v1/conditions/common-facts?types=business_request,project
func (s *Server) CommonConditionFacts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var types []string
	for _, t := range strings.Split(r.URL.Query().Get("types"), ",") {
		if t = strings.TrimSpace(t); t != "" {
			types = append(types, t)
		}
	}
	var facts []engine.FactInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		facts, err = s.Engine.CommonFacts(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), types)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, commonFactsResponse{Facts: facts})
}
