package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Impatti proposti dall'AI per una richiesta (funzione «impatti»). Le rotte stanno sotto
// /api/v1/demand/requests/{ref}: con il demand spento rispondono «module.disabled» come le altre;
// servono anche l'architettura accesa e il permesso di creare gli impatti della richiesta (quello
// dell'analisi tecnica). La proposta la fa il livello AI; la creazione passa dal servizio degli
// impatti (architecture.CreateImpact) con i permessi della persona e gli esiti tornano al livello
// AI per la resa delle proposte. La prova all'indietro è per chi amministra.

func (s *Server) impactsAIRoutes(mux *http.ServeMux) {
	const base = "/api/v1/demand/requests/{ref}/ai-impacts"
	mux.HandleFunc("GET "+base, inTenant(s.impAIOpen))
	mux.HandleFunc("POST "+base, inTenant(s.impAIPropose))
	mux.HandleFunc("POST "+base+"/decide", inTenant(s.impAIDecide))
	mux.HandleFunc("POST /api/v1/ai/backtest/impacts", adminOnly(s.impAIBacktest))
	s.intakeAIRoutes(mux)
}

// impAIGate: architettura accesa e permesso di creare gli impatti della richiesta. Scrive la
// risposta d'errore e restituisce false se non si può.
func (s *Server) impAIGate(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if off, err := s.modulesOff(r.Context(), p.TenantID); err == nil && off["architecture"] {
		writeProblem(w, r, http.StatusNotFound, "module.disabled", "il modulo «Architettura» è spento per questa organizzazione")
		return false
	}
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

// impAIOpen: le proposte ancora aperte della persona per la richiesta.
func (s *Server) impAIOpen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.impAIGate(w, r, p) {
		return
	}
	s.aiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.ai.OpenImpacts(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

// impAIPropose chiede al modello le applicazioni impattate dalla richiesta.
func (s *Server) impAIPropose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.impAIGate(w, r, p) {
		return
	}
	res, err := s.ai.Impacts(r.Context(), p.TenantID, actorOf(r, p), s.memberLang(r, p), r.PathValue("ref"))
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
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
	var in struct {
		Accept  []impAIAccept `json:"accept"`
		Discard []string      `json:"discard"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Accept) == 0 && len(in.Discard) == 0 {
		s.engineError(w, r, engine.InvalidCode("validation.demand.ai_impacts_nothing", "accept", "scegli almeno una proposta da creare o da scartare"))
		return
	}
	if !s.impAIGate(w, r, p) {
		return
	}
	actor := actorOf(r, p)
	ref := r.PathValue("ref")
	var open *ai.ImpactsResult
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		open, err = s.ai.OpenImpacts(r.Context(), tx, actor, ref)
		return err
	})
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	byID := map[string]ai.ImpactProposal{}
	for _, x := range open.Proposals {
		byID[x.ID] = x
	}
	out := struct {
		Created   []impAICreated      `json:"created"`
		Failed    []impAIFailed       `json:"failed"`
		Discarded int                 `json:"discarded"`
		Proposals []ai.ImpactProposal `json:"proposals"`
	}{Created: []impAICreated{}, Failed: []impAIFailed{}}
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
		err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			var err error
			im, err = s.arch.CreateImpact(langCtx(r.Context(), tx, p), tx, actor, open.Request, architecture.ImpactInput{ApplicationID: prop.ApplicationID, ChangeKind: &kind})
			return err
		})
		d := ai.ImpactDecision{ID: a.ID, RequestID: open.RequestID, Status: "accepted"}
		if kind != prop.ChangeKind {
			d.Status = "edited"
		}
		if err != nil {
			msg, ok := impactErrorText(err)
			if !ok {
				s.log.Warn("impatto dalla proposta dell'AI", "errore", err, "request_id", requestID(r.Context()))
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
	if err := s.ai.ImpactsDecided(r.Context(), p.TenantID, actor, decided); err != nil {
		s.aiError(w, r, err)
		return
	}
	out.Proposals = []ai.ImpactProposal{}
	for _, x := range open.Proposals {
		if !done[x.ID] {
			out.Proposals = append(out.Proposals, x)
		}
	}
	writeJSON(w, http.StatusOK, out)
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
	var in struct {
		Limit int `json:"limit"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(60 * time.Minute)) // una chiamata al modello per richiesta
	res, err := s.ai.BacktestImpacts(r.Context(), p.TenantID, actorOf(r, p), s.memberLang(r, p), in.Limit)
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	if acc := r.Header.Get("Accept"); strings.Contains(acc, "text/plain") && !strings.Contains(acc, "application/json") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(res.Text))
		return
	}
	writeJSON(w, http.StatusOK, res)
}
