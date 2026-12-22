package problems

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	devsecopshttp "regia/internal/api/devsecops"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/problems"
	"regia/internal/platform/auth"
)

// Dal problema all'azione (migrazione 0056).
//
//	GET  /api/v1/problems/context?kind=&ref=[&control=]  azioni proposte, testi precompilati, collegamenti
//	POST /api/v1/problems/work-items                     crea il lavoro nel team e lo collega
//	POST /api/v1/problems/links                          registra un'azione svolta altrove (PR di adozione)
//	GET  /api/v1/elements/{ref}/problems                 i problemi da cui nasce un elemento di lavoro
func (s *Server) problemRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/problems/context", shared.InTenant(s.problemContext))
	mux.HandleFunc("POST /api/v1/problems/work-items", shared.InTenant(s.problemWorkItem))
	mux.HandleFunc("POST /api/v1/problems/links", shared.InTenant(s.problemLink))
	mux.HandleFunc("GET /api/v1/elements/{ref}/problems", shared.InTenant(s.problemOrigins))
}

// problemContext restituisce, per un problema indicato da kind e ref (e control), le azioni proposte, i testi precompilati e i collegamenti già fatti.
// Per un rilievo di vulnerabilità serve poter leggere le vulnerabilità o seguire quel rilievo (assegnato a sé o al proprio team).
func (s *Server) problemContext(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*problems.Context, error) {
		// Il contesto di un rilievo porta CVE, pacchetto e scadenza: è di chi legge le vulnerabilità, e di chi
		// segue quella (gli è assegnata, o è del team di cui è referente), che ne apre anche il dettaglio.
		if q.Get("kind") == "finding" && !devsecopshttp.SeesVulns(p) {
			if ok, err := devsecops.Follows(r.Context(), tx, p.MemberID, q.Get("ref")); err != nil {
				return nil, err
			} else if !ok {
				return nil, engine.ErrForbidden
			}
		}
		return s.Problems.Context(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), q.Get("kind"), q.Get("ref"), q.Get("control"))
	})
}

// problemWorkItem crea nel team il lavoro che risolve un problema e lo collega al problema.
func (s *Server) problemWorkItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in problems.WorkInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*problems.Link, error) {
		return s.Problems.CreateWork(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// problemLink registra come collegamento a un problema un'azione svolta altrove, per esempio una PR di adozione.
func (s *Server) problemLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in problems.LinkInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*problems.Link, error) {
		return s.Problems.AddLink(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// problemOrigins elenca i problemi da cui nasce un elemento di lavoro.
func (s *Server) problemOrigins(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Problems.Origins(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return originsResponse{Items: items}, err
	})
}

type originsResponse struct {
	Items []problems.Origin `json:"items"`
}
