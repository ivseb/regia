package demand

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) intakeAIRoutes(mux *http.ServeMux) {
	const base = "/api/v1/demand/requests/{ref}/ai-intake"
	mux.HandleFunc("GET "+base, shared.InTenant(s.intakeAIGet))
	mux.HandleFunc("POST "+base+"/risk", shared.InTenant(s.intakeAIRisk))
}

// StartSubmitAnalysis avvia l'analisi all'invio di una richiesta appena creata (se accesa).
// Niente di qui ferma l'invio: gli errori finiscono nel log e nell'esito.
func (s *Server) StartSubmitAnalysis(r *http.Request, p *auth.Principal, el *engine.Element) {
	if s.Assistant == nil || el == nil || el.TypeKey != architecture.RequestType {
		return
	}
	archOn := true
	if off, err := s.ModulesOff(r.Context(), p.TenantID); err == nil && off["architecture"] {
		archOn = false
	}
	s.Assistant.StartSubmitAnalysis(r.Context(), ai.SubmitInput{TenantID: p.TenantID, RequestID: el.ID, Submitter: shared.ActorOf(r, p),
		Lang: s.MemberLang(r, p), Architecture: archOn})
}

// intakeAIGate: chi può fare l'analisi della richiesta (chi scrive gli elementi o ha un ruolo di
// analisi); il richiedente del portale no. Scrive la risposta d'errore e restituisce false.
func (s *Server) intakeAIGate(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	var an *architecture.Analysis
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		an, err = s.Architecture.Analysis(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return false
	}
	if !an.CanEdit {
		s.EngineError(w, r, engine.ErrForbidden)
		return false
	}
	return true
}

// intakeAIGet: l'esito dell'analisi all'invio ({"analysis": null} se non c'è stata).
func (s *Server) intakeAIGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.intakeAIGate(w, r, p) {
		return
	}
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		in, err := s.Assistant.SubmitIntake(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return map[string]any{"analysis": in}, err
	})
}

// intakeAIRisk accetta o scarta la categoria di rischio proposta: {"accept": true|false}.
func (s *Server) intakeAIRisk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Accept bool `json:"accept"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if !s.intakeAIGate(w, r, p) {
		return
	}
	res, err := s.Assistant.DecideIntakeRisk(r.Context(), p.TenantID, shared.ActorOf(r, p), r.PathValue("ref"), in.Accept)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"analysis": res})
}
