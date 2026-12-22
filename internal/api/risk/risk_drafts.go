package risk

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// notificationDrafts elenca le versioni della bozza di una notifica all'autorità.
func (s *Server) notificationDrafts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	type out struct {
		Notification *risk.Notification  `json:"notification"`
		Items        []risk.DraftVersion `json:"items"`
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*out, error) {
		n, vs, err := s.Risk.DraftVersions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return &out{Notification: n, Items: vs}, nil
	})
}

// notificationDraftExport scarica una versione della bozza di notifica.
// Risponde 404 se la versione non esiste.
func (s *Server) notificationDraftExport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || version < 1 {
		shared.WriteProblem(w, r, http.StatusNotFound, "element.not_found", "versione inesistente")
		return
	}
	var n *risk.Notification
	var v *risk.DraftVersion
	if err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		n, v, err = s.Risk.DraftVersionOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), version)
		return err
	}); err != nil {
		s.EngineError(w, r, err)
		return
	}
	name := strings.ToLower(n.IncidentKey + "-" + n.SchemeKey + "-" + n.StageKey + "-v" + strconv.Itoa(v.Version))
	if r.URL.Query().Get("format") == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(draftExport{Format: "regia.notification-draft/v1", Incident: n.IncidentKey, IncidentTitle: n.Incident,
			Scheme: n.SchemeKey, SchemeName: n.SchemeName, Stage: n.StageKey, StageName: n.StageName,
			Version: v.Version, Source: v.Source, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt,
			Submitted: false, Sources: risk.SourcesFor(n), Fields: v.Fields, Content: v.Content})
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.md"`)
	_, _ = w.Write([]byte(v.Content))
}
