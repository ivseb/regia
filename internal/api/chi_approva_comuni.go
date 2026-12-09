package api

import (
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Dati comuni a più tipi per la condizione libera di «Chi approva» senza tipo unico (budget, trasferimenti):
//
//	GET /api/v1/conditions/common-facts?types=business_request,project
func (s *Server) commonConditionFacts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var types []string
	for _, t := range strings.Split(r.URL.Query().Get("types"), ",") {
		if t = strings.TrimSpace(t); t != "" {
			types = append(types, t)
		}
	}
	var facts []engine.FactInfo
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		facts, err = s.eng.CommonFacts(langCtx(r.Context(), tx, p), tx, actorOf(r, p), types)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"facts": facts})
}
