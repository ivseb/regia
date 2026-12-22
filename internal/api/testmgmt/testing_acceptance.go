package testmgmt

import (
	"bytes"
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Accettazione firmata dal business e matrice di tracciabilità (docs/test-management.md):
//
//	POST /api/v1/testing/cycles/{id}/acceptance   chiede l'accettazione del ciclo (corpo vuoto); 422 con le righe se i criteri non bastano
//	GET  /api/v1/approvals/steps/{id}/signature       ciò che si firma: {kind: "test_acceptance", review} o {kind: "page", page};
//	                                              lo vede chi decide il passo, chi l'ha chiesto e chi l'ha deciso, senza element.read
//	GET  /api/v1/projects/{ref}/traceability      matrice del progetto (?uncovered=true, ?defects=true)
//	GET  /api/v1/projects/{ref}/traceability.csv  la stessa matrice in CSV
//
// Tipo, progetto e criteri di uscita del ciclo si impostano con POST/PUT /testing/cycles
// ({"kind": "acceptance", "project": "PRJ-3", "exit_criteria": {...}}); GET /testing/cycles accetta ?kind= e ?project=.
func (s *Server) testingAcceptanceRoutes(mux *http.ServeMux) {
	s.acceptancePlanRoutes(mux)
	mux.HandleFunc("POST /api/v1/testing/cycles/{id}/acceptance", shared.InTenant(s.tmRequestAcceptance))
	mux.HandleFunc("GET /api/v1/approvals/steps/{id}/signature", shared.InTenant(s.approvalStepSign))
	mux.HandleFunc("GET /api/v1/projects/{ref}/traceability", shared.InTenant(s.tmTraceability))
	mux.HandleFunc("GET /api/v1/projects/{ref}/traceability.csv", shared.InTenant(s.tmTraceabilityCSV))
}

// tmRequestAcceptance chiede la firma del business sul ciclo di accettazione.
// Se i criteri di uscita non bastano risponde 422 con le righe che mancano.
func (s *Server) tmRequestAcceptance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CycleView, error) {
		return s.TestManagement.RequestAcceptance(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func traceFilter(r *http.Request) testmgmt.TraceFilter {
	q := r.URL.Query()
	return testmgmt.TraceFilter{OnlyUncovered: q.Get("uncovered") == "true", OnlyDefects: q.Get("defects") == "true"}
}

// tmTraceability restituisce la matrice di tracciabilità di un progetto.
// Con `uncovered=true` solo ciò che non è coperto; con `defects=true` solo ciò che ha difetti.
func (s *Server) tmTraceability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Matrix, error) {
		return s.TestManagement.Traceability(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), traceFilter(r))
	})
}

// tmTraceabilityCSV scarica in CSV la matrice di tracciabilità di un progetto, con gli stessi filtri della matrice.
func (s *Server) tmTraceabilityCSV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var buf bytes.Buffer
	var name string
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		ctx := shared.LangCtx(r.Context(), tx, p)
		m, err := s.TestManagement.Traceability(ctx, tx, shared.ActorOf(r, p), r.PathValue("ref"), traceFilter(r))
		if err != nil {
			return err
		}
		name = m.Project.Key
		return m.WriteCSV(ctx, &buf)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="tracciabilita-`+name+`-`+time.Now().Format(time.DateOnly)+`.csv"`)
	_, _ = w.Write(buf.Bytes())
}

// approvalStepSign: ciò che si firma, per chi deve decidere il passo (approval.StepRequest), senza element.read.
func (s *Server) approvalStepSign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out any
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		actor := shared.ActorOf(r, p)
		reqID, subject, ok, err := s.Approvals.StepRequest(r.Context(), tx, actor, r.PathValue("id"))
		if err != nil {
			return err
		}
		if !ok {
			return engine.ErrForbidden
		}
		// Riaprendo il collegamento dopo la decisione la pagina dice cosa si è deciso, chi e quando, senza
		// riproporre i pulsanti (prima ricomparivano e «Firma» rispondeva «la decisione è già stata presa»).
		decided, err := approval.StepDecided(r.Context(), tx, r.PathValue("id"), actor.MemberID)
		if err != nil {
			return err
		}
		asked, err := approval.StepAsked(r.Context(), tx, reqID, actor.MemberID)
		if err != nil {
			return err
		}
		if subject == testmgmt.SubjectAcceptance {
			rv, err := s.TestManagement.AcceptanceReviewOf(shared.LangCtx(r.Context(), tx, p), tx, reqID)
			if err != nil {
				return err
			}
			out = acceptanceSignDTO{Kind: "test_acceptance", Review: rv, Decided: decided, Asked: asked}
			return nil
		}
		var pg *knowledge.PageToSign
		if pg, err = s.Knowledge.PageForApproval(r.Context(), tx, reqID); err != nil {
			return err
		}
		out = pageSignDTO{Kind: "page", Page: pg, Decided: decided, Asked: asked}
		return nil
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}
