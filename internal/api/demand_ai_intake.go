package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Analisi all'invio della richiesta (internal/ai/submit.go): parte dopo la creazione interna e
// dopo l'invio dal portale, in background; l'esito (categoria di rischio proposta e quante
// applicazioni sono state proposte) lo legge e lo decide chi fa l'analisi della richiesta, nella
// scheda Analisi. Le rotte stanno sotto /api/v1/demand/requests/{ref}: con il demand spento
// rispondono «module.disabled» come le altre.

func (s *Server) intakeAIRoutes(mux *http.ServeMux) {
	const base = "/api/v1/demand/requests/{ref}/ai-intake"
	mux.HandleFunc("GET "+base, inTenant(s.intakeAIGet))
	mux.HandleFunc("POST "+base+"/risk", inTenant(s.intakeAIRisk))
}

// startSubmitAnalysis avvia l'analisi all'invio di una richiesta appena creata (se accesa).
// Niente di qui ferma l'invio: gli errori finiscono nel log e nell'esito.
func (s *Server) startSubmitAnalysis(r *http.Request, p *auth.Principal, el *engine.Element) {
	if s.ai == nil || el == nil || el.TypeKey != architecture.RequestType {
		return
	}
	archOn := true
	if off, err := s.modulesOff(r.Context(), p.TenantID); err == nil && off["architecture"] {
		archOn = false
	}
	s.ai.StartSubmitAnalysis(r.Context(), ai.SubmitInput{TenantID: p.TenantID, RequestID: el.ID, Submitter: actorOf(r, p),
		Lang: s.memberLang(r, p), Architecture: archOn})
}

// intakeAIGate: chi può fare l'analisi della richiesta (chi scrive gli elementi o ha un ruolo di
// analisi); il richiedente del portale no. Scrive la risposta d'errore e restituisce false.
func (s *Server) intakeAIGate(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	var an *architecture.Analysis
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		an, err = s.arch.Analysis(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return false
	}
	if !an.CanEdit {
		s.engineError(w, r, engine.ErrForbidden)
		return false
	}
	return true
}

// intakeAIGet: l'esito dell'analisi all'invio ({"analysis": null} se non c'è stata).
func (s *Server) intakeAIGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.intakeAIGate(w, r, p) {
		return
	}
	s.aiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		in, err := s.ai.SubmitIntake(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return map[string]any{"analysis": in}, err
	})
}

// intakeAIRisk accetta o scarta la categoria di rischio proposta: {"accept": true|false}.
func (s *Server) intakeAIRisk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Accept bool `json:"accept"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if !s.intakeAIGate(w, r, p) {
		return
	}
	res, err := s.ai.DecideIntakeRisk(r.Context(), p.TenantID, actorOf(r, p), r.PathValue("ref"), in.Accept)
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"analysis": res})
}
