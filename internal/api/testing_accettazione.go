package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Accettazione firmata dal business e matrice di tracciabilità (docs/test-management.md):
//
//	POST /api/v1/testing/cycles/{id}/acceptance   chiede l'accettazione del ciclo (corpo vuoto); 422 con le righe se i criteri non bastano
//	GET  /api/v1/approvals/steps/{id}/firma       ciò che si firma: {kind: "test_acceptance", review} o {kind: "page", page};
//	                                              lo vede chi decide il passo, chi l'ha chiesto e chi l'ha deciso, senza element.read
//	GET  /api/v1/projects/{ref}/traceability      matrice del progetto (?uncovered=true, ?defects=true)
//	GET  /api/v1/projects/{ref}/traceability.csv  la stessa matrice in CSV
//
// Tipo, progetto e criteri di uscita del ciclo si impostano con POST/PUT /testing/cycles
// ({"kind": "accettazione", "project": "PRJ-3", "exit_criteria": {...}}); GET /testing/cycles accetta ?kind= e ?project=.
func (s *Server) testingAcceptanceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/testing/cycles/{id}/acceptance", inTenant(s.tmRequestAcceptance))
	mux.HandleFunc("GET /api/v1/approvals/steps/{id}/firma", inTenant(s.approvalStepSign))
	mux.HandleFunc("GET /api/v1/projects/{ref}/traceability", inTenant(s.tmTraceability))
	mux.HandleFunc("GET /api/v1/projects/{ref}/traceability.csv", inTenant(s.tmTraceabilityCSV))
}

func (s *Server) tmRequestAcceptance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CycleView, error) {
		return s.tm.RequestAcceptance(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func traceFilter(r *http.Request) testmgmt.TraceFilter {
	q := r.URL.Query()
	return testmgmt.TraceFilter{OnlyUncovered: q.Get("uncovered") == "true", OnlyDefects: q.Get("defects") == "true"}
}

func (s *Server) tmTraceability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Matrix, error) {
		return s.tm.Traceability(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), traceFilter(r))
	})
}

func (s *Server) tmTraceabilityCSV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var buf bytes.Buffer
	var name string
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		ctx := langCtx(r.Context(), tx, p)
		m, err := s.tm.Traceability(ctx, tx, actorOf(r, p), r.PathValue("ref"), traceFilter(r))
		if err != nil {
			return err
		}
		name = m.Project.Key
		return m.WriteCSV(ctx, &buf)
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="tracciabilita-`+name+`-`+time.Now().Format(time.DateOnly)+`.csv"`)
	_, _ = w.Write(buf.Bytes())
}

// approvalStepSign: ciò che si firma, per chi deve decidere il passo (approval.StepRequest), senza element.read.
func (s *Server) approvalStepSign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out map[string]any
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		actor := actorOf(r, p)
		reqID, subject, ok, err := s.approvals.StepRequest(r.Context(), tx, actor, r.PathValue("id"))
		if err != nil {
			return err
		}
		if !ok {
			return engine.ErrForbidden
		}
		// C23: riaprendo il collegamento dopo la decisione la pagina dice cosa si è deciso, chi e quando, senza
		// riproporre i pulsanti (prima ricomparivano e «Firma» rispondeva «la decisione è già stata presa»).
		decided, err := stepDecided(r.Context(), tx, r.PathValue("id"), actor.MemberID)
		if err != nil {
			return err
		}
		asked, err := stepAsked(r.Context(), tx, reqID, actor.MemberID)
		if err != nil {
			return err
		}
		if subject == testmgmt.SubjectAcceptance {
			rv, err := s.tm.AcceptanceReviewOf(langCtx(r.Context(), tx, p), tx, reqID)
			if err != nil {
				return err
			}
			out = map[string]any{"kind": "test_acceptance", "review": rv, "decided": decided, "asked": asked}
			return nil
		}
		var pg *knowledge.PageToSign
		if pg, err = s.kb.PageForApproval(r.Context(), tx, reqID); err != nil {
			return err
		}
		out = map[string]any{"kind": "page", "page": pg, "decided": decided, "asked": asked}
		return nil
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// stepDecision è la decisione già presa sul passo da firmare: nil se il passo aspetta ancora.
type stepDecision struct {
	Outcome string    `json:"outcome"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
	Note    string    `json:"note"`
	// Mine: la decisione l'ha presa chi guarda («Hai firmato il …»).
	Mine bool `json:"mine"`
}

// stepAskedBy: chi ha chiesto la firma e quando, per chi deve firmare e vuole prima fare una domanda (C20).
type stepAskedBy struct {
	By    string    `json:"by"`
	Email string    `json:"email,omitempty"`
	At    time.Time `json:"at"`
}

func stepAsked(ctx context.Context, tx pgx.Tx, requestID, memberID string) (*stepAskedBy, error) {
	var a stepAskedBy
	err := tx.QueryRow(ctx, `select m.display_name, coalesce(m.email, ''), rq.requested_at from approval_requests rq
		join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
		where rq.id::text = $1 and m.id::text <> $2`, requestID, memberID).Scan(&a.By, &a.Email, &a.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &a, err
}

func stepDecided(ctx context.Context, tx pgx.Tx, stepID, memberID string) (*stepDecision, error) {
	var d stepDecision
	var at *time.Time
	err := tx.QueryRow(ctx, `select st.decision, coalesce(m.display_name, ''), st.decided_at, coalesce(st.comment, ''), st.decided_by is not null and st.decided_by::text = $2
		from approval_steps st left join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
		where st.id = $1 and st.decision <> 'pending'`, stepID, memberID).Scan(&d.Outcome, &d.By, &at, &d.Note, &d.Mine)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if at != nil {
		d.At = *at
	}
	return &d, nil
}
