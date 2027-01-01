package programs

import (
	"encoding/json"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	testmgmthttp "regia/internal/api/testmgmt"
	"regia/internal/modules/programs"
	"regia/internal/platform/auth"
)

func (s *Server) programRoutes(m *http.ServeMux) {
	const base = "/api/v1/org/programs"
	s.defectRoutes(m)
	(&testmgmthttp.Server{State: s.State}).PreparationRoutes(m)
	m.HandleFunc("GET "+base, s.SessionOnly(s.programOverview))
	m.HandleFunc("GET "+base+"/items", shared.Can("element.read", s.programItems))
	m.HandleFunc("GET "+base+"/configuration", s.SessionOnly(s.programConfiguration))
	m.HandleFunc("POST "+base+"/configuration", s.SessionOnly(s.saveProgramConfiguration))
	m.HandleFunc("POST "+base+"/items", s.SessionOnly(s.publishProgramItem))
}

// programOverview restituisce il quadro dei programmi visibili a chi chiama, con i loro avanzamenti.
func (s *Server) programOverview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantRawJSON[programs.OverviewView](s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
		return programs.Overview(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// programItems elenca le richieste e i progetti dei programmi visibili a chi chiama; program restringe a un programma («all» per tutti) e mine=true a ciò che la riguarda.
// Richiede il permesso element.read.
func (s *Server) programItems(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantRawJSON[[]programs.ItemView](s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
		return programs.Items(r.Context(), tx, shared.ActorOf(r, p), q.Get("program"), q.Get("mine") == "true")
	})
}

// programConfiguration restituisce la configurazione dei programmi (programmi, incarichi e applicazioni); riservata a chi amministra l'organizzazione.
func (s *Server) programConfiguration(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantRawJSON[programs.ConfigurationView](s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
		return programs.Configuration(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// saveProgramConfiguration salva un programma nella configurazione; con preview=true esegue le stesse regole senza pubblicare.
func (s *Server) saveProgramConfiguration(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var a programs.Program
	if !shared.DecodeJSON(w, r, &a) {
		return
	}
	shared.TenantRawJSON[programs.SaveView](s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
		return programs.Save(r.Context(), tx, shared.ActorOf(r, p), a, r.URL.Query().Get("preview") == "true")
	})
}

// publishProgramItem assegna una richiesta o un progetto a un programma e ne imposta partecipanti e sintesi pubblicata; riservato a chi amministra l'organizzazione.
// Un elemento riservato non si può pubblicare e risponde «non trovato» se il riferimento non esiste.
func (s *Server) publishProgramItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in programs.Publication
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) { return nil, programs.Publish(r.Context(), tx, shared.ActorOf(r, p), in) })
}
