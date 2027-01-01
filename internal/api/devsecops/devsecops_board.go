package devsecops

import (
	"encoding/json"
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

func (s *Server) boardRoutes(mux *http.ServeMux) {
	type board = func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error)
	serve := func(f board) func(http.ResponseWriter, *http.Request, *auth.Principal) {
		return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
			shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) { return f(tx, r, shared.ActorOf(r, p), boardFilter(r)) })
		}
	}
	read := func(f board) http.HandlerFunc { return shared.InTenant(serve(f)) }
	mux.HandleFunc("GET /api/v1/devsecops/delivery-summary", shared.InTenant(s.deliveryDesk))
	mux.HandleFunc("GET /api/v1/devsecops/pipelines", shared.InTenant(s.pipelineDesk))
	mux.HandleFunc("GET /api/v1/devsecops/pipelines/applications", read(s.pipelinesByApplication))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/exposure", shared.Reads(rbac.VulnRead, s.exposureDesk))
	mux.HandleFunc("GET /api/v1/devsecops/dashboard", read(s.serviceDashboard))
	mux.HandleFunc("GET /api/v1/devsecops/decisions", read(s.decisionsDesk))
	mux.HandleFunc("GET /api/v1/devsecops/development", read(s.developmentDesk))
	mux.HandleFunc("GET /api/v1/devsecops/development/updates", read(s.developmentUpdates))
	mux.HandleFunc("GET /api/v1/devsecops/release-board", read(s.releaseBoard))
	// Gli interventi sono le vulnerabilità viste per rimedio (pacchetto, CVE, scadenza): di chi le legge.
	mux.HandleFunc("GET /api/v1/devsecops/interventions", shared.Reads(rbac.VulnRead, serve(s.interventionsDesk)))
	mux.HandleFunc("GET /api/v1/devsecops/journeys", read(s.journeysDesk))
	mux.HandleFunc("GET /api/v1/devsecops/signals", read(s.signalsDesk))
	mux.HandleFunc("POST /api/v1/devsecops/releases/{id}/certify", shared.InTenant(s.certifyRelease))
}

// deliveryDesk riepiloga le consegne fuori piano e i tempi di ripristino in produzione negli ultimi 90 giorni.
func (s *Server) deliveryDesk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantRawJSON[devboard.DeliveryView](s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
		return s.DevSecOps.DeliveryDesk(r.Context(), tx, shared.ActorOf(r, p), boardFilter(r))
	})
}

// pipelineDesk elenca i servizi con l'ultimo esito, filtrabili per stato.
// Con service restituisce invece la cronologia dei controlli di quel servizio.
func (s *Server) pipelineDesk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	service := q.Get("service")
	query := func(tx pgx.Tx) (json.RawMessage, error) {
		return s.DevSecOps.PipelineDesk(r.Context(), tx, shared.ActorOf(r, p), boardFilter(r), q.Get("status"), service, offset)
	}
	if service != "" {
		shared.TenantRawJSON[devboard.PipelineHistoryView](s.State, w, r, p, true, http.StatusOK, query)
		return
	}
	shared.TenantRawJSON[devboard.PipelineFleetView](s.State, w, r, p, true, http.StatusOK, query)
}

// pipelinesByApplication restituisce le applicazioni con le loro pipeline, divise per chi deve muoversi: il ramo principale che non passa i controlli, le modifiche che aspettano chi le guarda, quelle da sistemare. `mine=1` restringe a quelle dei team di chi chiede.
func (s *Server) pipelinesByApplication(tx pgx.Tx, r *http.Request, a engine.Actor, _ devsecops.MatrixFilter) (any, error) {
	return s.DevSecOps.PipelinesByApplication(r.Context(), tx, a, r.URL.Query().Get("mine") == "1")
}

// exposureDesk restituisce l'esposizione alle vulnerabilità, filtrabile per stato, con paginazione per `offset`. Richiede il permesso di lettura delle vulnerabilità.
func (s *Server) exposureDesk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	shared.TenantRawJSON[devboard.ExposureView](s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
		return s.DevSecOps.ExposureDesk(r.Context(), tx, shared.ActorOf(r, p), boardFilter(r), q.Get("status"), offset)
	})
}

// serviceDashboard restituisce il cruscotto dei servizi sul periodo di `days` giorni. Senza `days` usa il periodo predefinito, un valore non numerico o non positivo è rifiutato.
func (s *Server) serviceDashboard(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
	days := 0
	if v := r.URL.Query().Get("days"); v != "" {
		var err error
		if days, err = strconv.Atoi(v); err != nil || days <= 0 {
			return nil, engine.InvalidValue("days", "il periodo è un numero di giorni")
		}
	}
	return s.DevSecOps.ServiceDashboardOf(r.Context(), tx, a, fl, days)
}

// decisionsDesk elenca le decisioni in attesa nel perimetro filtrato.
func (s *Server) decisionsDesk(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
	return s.DevSecOps.DecisionsOf(r.Context(), tx, a, fl)
}

// developmentDesk restituisce lo stato dello sviluppo nel perimetro filtrato.
func (s *Server) developmentDesk(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
	return s.DevSecOps.DevelopmentOf(r.Context(), tx, a, fl)
}

// developmentUpdates restituisce gli aggiornamenti dello sviluppo nel perimetro filtrato.
func (s *Server) developmentUpdates(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
	return s.DevSecOps.UpdatesOf(r.Context(), tx, a, fl)
}

// releaseBoard restituisce la bacheca dei rilasci nel perimetro filtrato.
func (s *Server) releaseBoard(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
	return s.DevSecOps.ReleaseBoardOf(r.Context(), tx, a, fl)
}

// interventionsDesk elenca gli interventi, cioè le vulnerabilità viste per rimedio (pacchetto, CVE, scadenza). Filtrabili per gravità; richiede il permesso di lettura delle vulnerabilità.
func (s *Server) interventionsDesk(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
	return s.DevSecOps.InterventionsOf(r.Context(), tx, a, devsecops.InterventionFilter{MatrixFilter: fl, Severity: r.URL.Query().Get("severity")})
}

// journeysDesk elenca i percorsi di consegna, filtrabili per applicazione.
func (s *Server) journeysDesk(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
	items, err := s.DevSecOps.JourneysOf(r.Context(), tx, a, fl.Application)
	return itemsOut{Items: items}, err
}

// signalsDesk elenca i segnali nel perimetro filtrato.
func (s *Server) signalsDesk(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
	items, err := s.DevSecOps.SignalsOf(r.Context(), tx, a, fl)
	return itemsOut{Items: items}, err
}

// certifyRelease certifica un rilascio e restituisce la certificazione creata.
func (s *Server) certifyRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.CertifyRelease(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func boardFilter(r *http.Request) devsecops.MatrixFilter {
	q := r.URL.Query()
	return devsecops.MatrixFilter{Team: q.Get("team"), Application: q.Get("application"), Mine: q.Get("mine") == "1", Q: q.Get("q"), Origin: q.Get("origin")}
}
