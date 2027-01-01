package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// Governo dei progetti (modules/projects/oversight): lo legge chi pianifica tutti i progetti e chi verifica, agisce solo il
// primo.
//
//	GET  /api/v1/projects/oversight              progetti, attese, passi saltati e mancanti
//	GET  /api/v1/projects/oversight/times        tempi dei team e delle fasi, senza nomi di persone
//	POST /api/v1/projects/oversight/point        fa il punto: da qui si conta che cosa cambia
//	POST /api/v1/projects/oversight/read         segna riletto un passo saltato
//	POST /api/v1/projects/oversight/remind       sollecita chi è in ritardo
//	GET  /api/v1/projects/{ref}/followed-path    i passi di un progetto, per com'è andato ognuno
func (s *Server) projectOversightRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/projects/oversight", shared.InTenant(s.projectsOversight))
	mux.HandleFunc("GET /api/v1/projects/oversight/times", shared.InTenant(s.projectsOversightTimes))
	mux.HandleFunc("POST /api/v1/projects/oversight/point", shared.InTenant(s.takeOversightPoint))
	mux.HandleFunc("POST /api/v1/projects/oversight/read", shared.InTenant(s.markSkipRead))
	mux.HandleFunc("POST /api/v1/projects/oversight/remind", shared.InTenant(s.remindWait))
	mux.HandleFunc("GET /api/v1/projects/{ref}/followed-path", shared.InTenant(s.projectFollowedPath))
}

// oversightItem indica una voce della pagina: il suo tipo e il suo identificativo.
type oversightItem struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// projectsOversight dà i progetti aperti con il loro stato, chi deve muoversi, i passi saltati e quelli mancanti. I nomi delle persone compaiono solo sulle voci in ritardo.
func (s *Server) projectsOversight(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Oversight, error) {
		return s.Projects.Oversight(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// projectsOversightTimes dà quanto ci mettono i team a rispondere e quanto restano i progetti in ogni fase, negli ultimi tre mesi. Non contiene nomi di persone.
func (s *Server) projectsOversightTimes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.OversightTimes, error) {
		return s.Projects.OversightTimes(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// projectFollowedPath dà i passi dovuti di un progetto, fase per fase, per com’è andato ognuno.
func (s *Server) projectFollowedPath(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.FollowedPath, error) {
		return s.Projects.FollowedPath(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// takeOversightPoint segna lo stato di tutti i progetti in questo momento: da qui si conta che cosa cambia.
func (s *Server) takeOversightPoint(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Projects.TakeOversightPoint(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// markSkipRead segna riletto un passo saltato con un motivo.
func (s *Server) markSkipRead(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in oversightItem
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Projects.MarkSkipRead(r.Context(), tx, shared.ActorOf(r, p), in.Kind, in.ID)
	})
}

// remindWait sollecita chi deve rispondere, decidere o far avanzare un progetto. Solo se è in ritardo, e una volta al giorno.
func (s *Server) remindWait(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in oversightItem
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Projects.RemindWait(r.Context(), tx, shared.ActorOf(r, p), in.Kind, in.ID)
	})
}
