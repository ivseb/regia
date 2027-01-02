package devsecops

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// GateInit collega al controllo di rilascio le evidenze GRC, le approvazioni e l’indirizzo pubblico dell’istanza.
func (s *Server) GateInit(o shared.Options) {
	if s.DevSecOps != nil {
		s.DevSecOps.PublicURL = o.BaseURL
		s.DevSecOps.SetGate(s.GRC, o.Approvals)
	}
}

func (s *Server) gateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/devsecops/gate", shared.Can(rbac.DevsecopsGate, s.gateDecide))
	mux.HandleFunc("POST /api/v1/devsecops/gate/preview", shared.InTenant(s.gatePreview))
	mux.HandleFunc("POST /api/v1/devsecops/gate/release", shared.InTenant(s.gateRelease))
	mux.HandleFunc("GET /api/v1/devsecops/gate/config", shared.InTenant(s.gateConfig))
	mux.HandleFunc("PUT /api/v1/devsecops/gate/policies/{env}", shared.InTenant(s.gateSavePolicy))
	mux.HandleFunc("GET /api/v1/devsecops/gate/policies/{env}/history", shared.InTenant(s.gatePolicyHistory))
	mux.HandleFunc("DELETE /api/v1/devsecops/gate/policies/{env}", shared.InTenant(s.gateDeletePolicy))
	mux.HandleFunc("PUT /api/v1/devsecops/gate/approvers", shared.InTenant(s.gateSaveApprovers))
	mux.HandleFunc("PUT /api/v1/devsecops/gate/evidence-map", shared.InTenant(s.gateSaveEvidenceMap))
	mux.HandleFunc("GET /api/v1/devsecops/gate/decisions", shared.InTenant(s.gateDecisions))
	mux.HandleFunc("POST /api/v1/devsecops/gate/overrides", shared.InTenant(s.gateRequestOverride))
	mux.HandleFunc("POST /api/v1/devsecops/gate/overrides/{id}/revoke", shared.InTenant(s.gateRevokeOverride))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/gate", shared.InTenant(s.gatePanel))
}

type gateBody struct {
	Format string `json:"format"`
	// Application: codice del catalogo (API-CLI) o chiave (ARC-5). Service può bastare.
	Application string `json:"application,omitempty"`
	Service     string `json:"service,omitempty"`
	Environment string `json:"environment"`
	Change      string `json:"change,omitempty"`
	Request     string `json:"request,omitempty"`
	Version     string `json:"version,omitempty"`
	Commit      string `json:"commit,omitempty"`
	Digest      string `json:"digest,omitempty"`
	// At: solo per l'anteprima e per l'override dalla simulazione: l'istante da simulare (RFC 3339).
	At string `json:"at,omitempty"`
}

func (b gateBody) input() devsecops.GateInput {
	return devsecops.GateInput{Application: b.Application, Service: b.Service, Environment: b.Environment, Change: b.Change,
		Request: b.Request, Version: b.Version, Commit: b.Commit, Digest: b.Digest}
}

// testInput è la domanda di una simulazione: come input, più l'istante da simulare (vuoto = adesso) e il change
// dell'ultimo deploy della stessa versione quando nessuno lo indica.
func (b gateBody) testInput() (devsecops.GateInput, error) {
	in := b.input()
	in.Prova = true
	if strings.TrimSpace(b.At) != "" {
		at, err := time.Parse(time.RFC3339, strings.TrimSpace(b.At))
		if err != nil {
			return in, engine.InvalidCode("validation.devsecops.gate_at", "at", "data e ora non valide: usa il formato 2026-12-10T21:00:00+01:00")
		}
		in.At = &at
	}
	return in, nil
}

// gateDecide registra la decisione del gate per la pipeline.
// Richiede devsecops.gate. Con pass o warn risponde HTTP 200. Con fail risponde HTTP 409
// con il codice devsecops.gate_failed e il dettaglio delle regole in reasons.
func (s *Server) gateDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in gateBody
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	var out *devsecops.GateOutcome
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.DevSecOps.Decide(r.Context(), tx, shared.ActorOf(r, p), in.input())
		out.In(i18n.Lang(shared.LangCtx(r.Context(), tx, p))) // la decisione è già registrata: qui cambia solo la risposta
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	// Il client di integrazione legge la decisione anche nel conflitto.
	res := struct {
		*shared.Problem
		Format string `json:"format"`
		*devsecops.GateOutcome
	}{nil, contract.Version, out}
	if out.Result == "fail" {
		const status = http.StatusConflict
		p := shared.CompleteProblem(r, shared.Problem{Status: status, Code: "devsecops.gate_failed", Detail: out.Summary})
		res.Problem = &p
		shared.WriteProblemBody(w, status, res)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// gatePreview: "cosa succederebbe ora", senza registrare nulla. Con "policy" valuta una bozza.
func (s *Server) gatePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		gateBody
		Policy *devsecops.GatePolicy `json:"policy"`
	}
	a := shared.ActorOf(r, p)
	if !a.Has(devsecops.PermRead) {
		shared.WriteProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+devsecops.PermRead, map[string]any{"perm": devsecops.PermRead})
		return
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		input, err := in.testInput()
		if err != nil {
			return nil, err
		}
		out, err := s.DevSecOps.Evaluate(r.Context(), tx, a, input, in.Policy)
		return out.In(i18n.Lang(shared.LangCtx(r.Context(), tx, p))), err
	})
}

// gateRelease: per le versioni di un rilascio, che cosa dice il gate di produzione e chi ha accettato di
// andare avanti senza il via libera pieno (pagine «Rilasci»).
func (s *Server) gateRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []devsecops.ReleaseGateItem `json:"items"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	// È una lettura fatta in POST: non si avvisano le pagine aperte (events.go).
	shared.Quiet(r)
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, can, err := s.DevSecOps.ReleaseGates(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in.Items)
		return gatesOut{CanConfigure: can, Items: items}, err
	})
}

// gateConfig legge la configurazione del cancello.
func (s *Server) gateConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.GateConfig(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

// gateSavePolicy salva la politica del cancello di un ambiente. Se la voce richiede la doppia firma risponde
// 202 con l'identificativo della proposta; altrimenti la applica subito.
func (s *Server) gateSavePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.GatePolicy
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VGatePolicy, gateEnv(r), in, http.StatusOK)
}

// gatePolicyHistory elenca le versioni della politica del cancello di un ambiente, la più recente prima, a
// pagine.
func (s *Server) gatePolicyHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		items, err := s.DevSecOps.GatePolicyHistory(r.Context(), tx, shared.ActorOf(r, p), gateEnv(r), page)
		return historyResult(items, page), err
	})
}

// gateDeletePolicy toglie la politica del cancello di un ambiente; risponde 204, oppure 202 se serve la doppia
// firma.
func (s *Server) gateDeletePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VGatePolicyDelete, gateEnv(r), struct{}{}, http.StatusNoContent)
}

// gateSaveApprovers salva gli approvatori del cancello; se serve la doppia firma risponde 202 con
// l'identificativo della proposta.
func (s *Server) gateSaveApprovers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Approvers []devsecops.GateApprover `json:"approvers"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VGateApprovers, "", in, http.StatusOK)
}

// gateSaveEvidenceMap salva la mappa delle prove che il cancello richiede; se serve la doppia firma risponde
// 202 con l'identificativo della proposta.
func (s *Server) gateSaveEvidenceMap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []devsecops.EvidenceMapItem `json:"items"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VGateEvidence, "", in, http.StatusOK)
}

// gateDecisions elenca le decisioni del cancello con l'ultimo override. Con view=portfolio, summary o history
// cambia la forma della pagina; history richiede leader, la decisione di cui si vuole la storia.
func (s *Server) gateDecisions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		var page *devsecops.GatePage
		if view := q.Get("view"); view == "portfolio" || view == "summary" || view == "history" {
			offset, _ := strconv.Atoi(q.Get("offset"))
			page = &devsecops.GatePage{Offset: offset, Compact: view != "portfolio"}
			if view == "history" {
				page.Leader = q.Get("leader")
				if page.Leader == "" {
					return nil, engine.InvalidValue("leader", "decisione mancante")
				}
			}
		}
		items, err := s.DevSecOps.Decisions(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), devsecops.DecisionFilter{
			Application: q.Get("application"), Request: q.Get("request"), Change: q.Get("change"), Result: q.Get("result"), Search: q.Get("q"), Limit: limit, Page: page})
		if page != nil {
			return pagedOut{Items: items, Page: page}, err
		}
		return itemsOut{Items: items}, err
	})
}

// gateRequestOverride chiede un override per una decisione del cancello che è fallita, con motivo e durata in
// ore. In alternativa parte da una simulazione (test) e registra la decisione di quella domanda prima di
// chiedere di superarla. Risponde 201.
func (s *Server) gateRequestOverride(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
		Hours    int    `json:"hours"`
		// Senza decision: la simulazione da cui si chiede l'override (applicazione, ambiente, versione, change, istante).
		Test *gateBody `json:"test"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if in.Decision == "" && in.Test != nil {
			input, err := in.Test.testInput()
			if err != nil {
				return nil, err
			}
			return s.DevSecOps.RequestOverrideFor(r.Context(), tx, shared.ActorOf(r, p), input, in.Reason, in.Hours)
		}
		return s.DevSecOps.RequestOverride(r.Context(), tx, shared.ActorOf(r, p), in.Decision, in.Reason, in.Hours)
	})
}

// gateRevokeOverride ritira un override in attesa o approvato, con il motivo; risponde 204.
func (s *Server) gateRevokeOverride(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.DevSecOps.RevokeOverride(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// gatePanel restituisce il cancello di un elemento: le sue decisioni e i suoi override, a pagine se si indica
// offset.
func (s *Server) gatePanel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		var page *devsecops.GatePage
		var overrides *devsecops.HistoryPage
		if r.URL.Query().Has("offset") {
			offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			oo, _ := strconv.Atoi(r.URL.Query().Get("override_offset"))
			page = &devsecops.GatePage{Offset: offset, Compact: true}
			overrides = &devsecops.HistoryPage{Limit: 15, Offset: oo}
		}
		return s.DevSecOps.GatePanelPage(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), page, overrides)
	})
}

// gateEnv è la chiave dell'oggetto per i quattro occhi: l'ambiente scritto come lo salva il modulo.
func gateEnv(r *http.Request) string { return strings.ToLower(strings.TrimSpace(r.PathValue("env"))) }
