package externals

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/externals"
	"regia/internal/platform/auth"
)

// Server collega i gestori dell'area allo stato condiviso dell'istanza HTTP.
type Server struct{ *shared.State }

// Register collega al mux le rotte dell'area.
//
//	GET    /api/v1/external-services[?application=]    il censimento, o solo ciò che usa un'applicazione
//	POST   /api/v1/external-services                   aggiunge un servizio
//	PATCH  /api/v1/external-services/{id}              lo descrive
//	POST   /api/v1/external-services/{id}/steps        toglierlo, riprenderlo, unirlo, accettare ciò che manca, chiedere
//	PUT    /api/v1/external-services/{id}/uses/{ref}   un'applicazione lo usa
//	DELETE /api/v1/external-services/{id}/uses/{ref}   un'applicazione non lo usa più
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/external-services", shared.InTenant(s.list))
	mux.HandleFunc("POST /api/v1/external-services", shared.InTenant(s.create))
	mux.HandleFunc("PATCH /api/v1/external-services/{id}", shared.InTenant(s.update))
	mux.HandleFunc("POST /api/v1/external-services/{id}/steps", shared.InTenant(s.step))
	mux.HandleFunc("PUT /api/v1/external-services/{id}/uses/{ref}", shared.InTenant(s.use))
	mux.HandleFunc("DELETE /api/v1/external-services/{id}/uses/{ref}", shared.InTenant(s.unuse))
}

// list restituisce i servizi esterni con chi li usa, che cosa manca e che cosa si è deciso.
func (s *Server) list(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	f := externals.Filter{Application: r.URL.Query().Get("application")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*externals.List, error) {
		return s.Externals.List(r.Context(), tx, shared.ActorOf(r, p), f)
	})
}

// create aggiunge un servizio esterno al censimento.
func (s *Server) create(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in externals.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*externals.Item, error) {
		return s.Externals.Create(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// update descrive un servizio esterno: che cosa fa, che dati vede, chi ne risponde, che accordo c'è.
func (s *Server) update(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in externals.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*externals.Item, error) {
		return s.Externals.Update(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// step registra una decisione su un servizio esterno.
func (s *Server) step(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in externals.Step
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*externals.Item, error) {
		return s.Externals.Do(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// use dice che un'applicazione usa il servizio esterno.
func (s *Server) use(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.uses(w, r, p, true)
}

// unuse dice che un'applicazione non usa più il servizio esterno.
func (s *Server) unuse(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.uses(w, r, p, false)
}

func (s *Server) uses(w http.ResponseWriter, r *http.Request, p *auth.Principal, uses bool) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*externals.Item, error) {
		return s.Externals.Use(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("ref"), uses)
	})
}
