package devsecops

import (
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
)

// Metriche DORA delle quattro chiavi (devsecops.md §3.6, fase 5a): cruscotto, approfondimento,
// impostazioni con anteprima e ricalcolo.
func (s *Server) doraRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/dora", shared.InTenant(s.doraDashboard))
	mux.HandleFunc("GET /api/v1/devsecops/dora/drilldown", shared.InTenant(s.doraDrilldown))
	mux.HandleFunc("GET /api/v1/devsecops/dora/settings", shared.InTenant(s.doraSettings))
	mux.HandleFunc("PUT /api/v1/devsecops/dora/settings", shared.InTenant(s.doraSaveSettings))
	mux.HandleFunc("POST /api/v1/devsecops/dora/preview", shared.InTenant(s.doraPreview))
	mux.HandleFunc("POST /api/v1/devsecops/dora/recompute", shared.InTenant(s.doraRecompute))
}

// doraDashboard restituisce il cruscotto DORA per periodo (predefinito: mese) e ambito (predefinito:
// organizzazione): i quattro indicatori dell'ultimo periodo concluso, le serie dei grafici e l'eventuale
// confronto tra soggetti.
func (s *Server) doraDashboard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	period, scope := q.Get("period"), q.Get("scope")
	if period == "" {
		period = devsecops.PeriodMonth
	}
	if scope == "" {
		scope = devsecops.ScopeTenant
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		dash, err := s.DevSecOps.Dashboard(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), period, scope, q.Get("subject"), q.Get("compare"))
		if err != nil || q.Get("explain") != "1" {
			return dash, err
		}
		// La spiegazione di cosa ha contato ogni metrica, per la pagina «Metriche di consegna».
		dash.Explain, err = s.DevSecOps.DoraExplainOf(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), period, scope, dash.Subject.ID)
		return dash, err
	})
}

// doraDrilldown ricalcola dal dato grezzo un periodo di un soggetto DORA e ne elenca i deploy e gli incidenti.
// Richiede il parametro at (data e ora ISO 8601).
func (s *Server) doraDrilldown(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	at, err := time.Parse(time.RFC3339, q.Get("at"))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid", "serve at (data e ora ISO 8601)")
		return
	}
	period, scope := q.Get("period"), q.Get("scope")
	if period == "" {
		period = devsecops.PeriodMonth
	}
	if scope == "" {
		scope = devsecops.ScopeTenant
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Drilldown(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), period, scope, q.Get("subject"), at)
	})
}

// doraSettings restituisce le impostazioni DORA dell'organizzazione: soglie, finestra di calcolo e parole che
// segnalano un fallimento.
func (s *Server) doraSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.DoraSettings(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

// doraSaveSettings salva le impostazioni DORA e ricalcola i punti.
func (s *Server) doraSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.DoraSettings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SaveDoraSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// doraPreview mostra l'effetto di impostazioni DORA proposte senza salvarle, calcolato sul periodo indicato
// (predefinito: mese).
func (s *Server) doraPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Period   string                 `json:"period"`
		Settings devsecops.DoraSettings `json:"settings"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.Period == "" {
		in.Period = devsecops.PeriodMonth
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		rows, err := s.DevSecOps.Preview(r.Context(), tx, shared.ActorOf(r, p), in.Period, in.Settings)
		return itemsOut{Items: rows}, err
	})
}

// doraRecompute ricalcola a richiesta i punti DORA di tutta la finestra. Serve devsecops.admin o tenant.admin.
func (s *Server) doraRecompute(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Recompute(r.Context(), tx, shared.ActorOf(r, p))
	})
}
