package demand

import (
	"errors"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// ImpactsAIRoutes separa la proposta e la decisione sugli impatti della richiesta dalla verifica retrospettiva riservata agli amministratori.
func (s *Server) ImpactsAIRoutes(mux *http.ServeMux) {
	const base = "/api/v1/demand/requests/{ref}/ai-impacts"
	mux.HandleFunc("GET "+base, shared.InTenant(s.impAIOpen))
	mux.HandleFunc("POST "+base, shared.InTenant(s.impAIPropose))
	mux.HandleFunc("POST "+base+"/decide", shared.InTenant(s.impAIDecide))
	mux.HandleFunc("POST /api/v1/ai/backtest/impacts", shared.AdminOnly(s.impAIBacktest))
	s.intakeAIRoutes(mux)
}

// impAIGate: architettura accesa e permesso di creare gli impatti della richiesta. Scrive la
// risposta d'errore e restituisce false se non si può.
func (s *Server) impAIGate(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if off, err := s.ModulesOff(r.Context(), p.TenantID); err == nil && off["architecture"] {
		shared.WriteProblem(w, r, http.StatusNotFound, "module.disabled", "il modulo «Architettura» è spento per questa organizzazione")
		return false
	}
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

// impAIOpen: le proposte ancora aperte della persona per la richiesta.
func (s *Server) impAIOpen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.impAIGate(w, r, p) {
		return
	}
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.Assistant.OpenImpacts(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// impAIPropose chiede al modello le applicazioni impattate dalla richiesta.
func (s *Server) impAIPropose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.impAIGate(w, r, p) {
		return
	}
	res, err := s.Assistant.Impacts(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), r.PathValue("ref"))
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

type impAIAccept struct {
	ID         string  `json:"id"`
	ChangeKind *string `json:"change_kind"`
}

type impAICreated struct {
	ID        string `json:"id"`
	ImpactID  string `json:"impact_id"`
	ImpactKey string `json:"impact_key"`
	App       string `json:"application"`
	Edited    bool   `json:"edited"`
}

type impAIFailed struct {
	ID    string `json:"id"`
	App   string `json:"application"`
	Error string `json:"error"`
}

// impAIDecide crea gli impatti accettati (anche con un altro tipo di intervento) e scarta gli
// altri indicati.
func (s *Server) impAIDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in impactDecisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if len(in.Accept) == 0 && len(in.Discard) == 0 {
		s.EngineError(w, r, engine.InvalidCode("validation.demand.ai_impacts_nothing", "accept", "scegli almeno una proposta da creare o da scartare"))
		return
	}
	if !s.impAIGate(w, r, p) {
		return
	}
	actor := shared.ActorOf(r, p)
	ref := r.PathValue("ref")
	var open *ai.ImpactsResult
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		open, err = s.Assistant.OpenImpacts(r.Context(), tx, actor, ref)
		return err
	})
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	byID := map[string]ai.ImpactProposal{}
	for _, x := range open.Proposals {
		byID[x.ID] = x
	}
	out := impactDecisionOut{Created: []impAICreated{}, Failed: []impAIFailed{}}
	var decided []ai.ImpactDecision
	done := map[string]bool{}
	for _, a := range in.Accept {
		prop, ok := byID[a.ID]
		if !ok || done[a.ID] {
			continue // già decisa, di un'altra persona o inesistente
		}
		done[a.ID] = true
		kind := prop.ChangeKind
		if a.ChangeKind != nil && strings.TrimSpace(*a.ChangeKind) != "" {
			kind = strings.TrimSpace(*a.ChangeKind)
		}
		var im *architecture.Impact
		err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			var err error
			im, err = s.Architecture.CreateImpact(shared.LangCtx(r.Context(), tx, p), tx, actor, open.Request, architecture.ImpactInput{ApplicationID: prop.ApplicationID, ChangeKind: &kind, TechnicalNote: impactNote(prop)})
			return err
		})
		d := ai.ImpactDecision{ID: a.ID, RequestID: open.RequestID, Status: "accepted"}
		if kind != prop.ChangeKind {
			d.Status = "edited"
		}
		if err != nil {
			msg, ok := impactErrorText(err)
			if !ok {
				s.Log.Warn("impatto dalla proposta dell'AI", "error", err, "request_id", shared.RequestID(r.Context()))
			}
			d.Status, d.Error = "failed", msg
			out.Failed = append(out.Failed, impAIFailed{ID: a.ID, App: prop.Application, Error: msg})
		} else {
			d.ImpactID = im.ID
			out.Created = append(out.Created, impAICreated{ID: a.ID, ImpactID: im.ID, ImpactKey: im.Key, App: im.Application, Edited: d.Status == "edited"})
		}
		decided = append(decided, d)
	}
	for _, id := range in.Discard {
		if _, ok := byID[id]; !ok || done[id] {
			continue
		}
		done[id] = true
		decided = append(decided, ai.ImpactDecision{ID: id, RequestID: open.RequestID, Status: "discarded"})
		out.Discarded++
	}
	if err := s.Assistant.ImpactsDecided(r.Context(), p.TenantID, actor, decided); err != nil {
		s.AiError(w, r, err)
		return
	}
	out.Proposals = remainingProposals(open.Proposals, done)
	shared.WriteJSON(w, http.StatusOK, out)
}

// impactNote è ciò che resta scritto sull'impatto: la sintesi delle modifiche o, se manca, il motivo della proposta.
func impactNote(p ai.ImpactProposal) *string {
	if p.Changes != "" {
		return &p.Changes
	}
	return &p.Reason
}

func remainingProposals(proposals []ai.ImpactProposal, done map[string]bool) []ai.ImpactProposal {
	remaining := []ai.ImpactProposal{}
	for _, x := range proposals {
		if !done[x.ID] {
			remaining = append(remaining, x)
		}
	}
	return remaining
}

// impactErrorText è il motivo leggibile per cui un impatto non si è creato (false = errore interno).
func impactErrorText(err error) (string, bool) {
	var ve *engine.ValidationError
	switch {
	case errors.As(err, &ve):
		return ve.Msg, true
	case errors.Is(err, engine.ErrForbidden):
		return "non puoi creare impatti su questa richiesta", true
	case errors.Is(err, engine.ErrNotFound):
		return "applicazione o richiesta inesistente", true
	}
	return "errore interno: riprova", false
}

// impAIBacktest prova la funzione sulle richieste che hanno già impatti: {"limit": N} (20 se
// manca, al massimo 100). Risponde con i numeri e il riepilogo testuale.
func (s *Server) impAIBacktest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in impactBacktestInput
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(60 * time.Minute)) // una chiamata al modello per richiesta
	res, err := s.Assistant.BacktestImpacts(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), in.Limit)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	if acc := r.Header.Get("Accept"); strings.Contains(acc, "text/plain") && !strings.Contains(acc, "application/json") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(res.Text))
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}
