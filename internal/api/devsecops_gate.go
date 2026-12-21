package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// Gate di rilascio (devsecops.md §3.5): la pipeline chiede il
// permesso prima del deploy con un token API e il permesso devsecops.gate; le regole per
// ambiente, gli approvatori degli override e la mappatura delle evidenze si configurano da
// Configurazione → Gate di rilascio. Esempi curl in docs/devsecops-api.md.

func (s *Server) gateInit(o Options) {
	if s.dso != nil {
		s.dso.PublicURL = o.BaseURL
		s.dso.SetGate(s.grc, o.Approvals)
	}
}

func (s *Server) gateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/devsecops/gate", can(rbac.DevsecopsGate, s.gateDecide))
	mux.HandleFunc("POST /api/v1/devsecops/gate/preview", inTenant(s.gatePreview))
	mux.HandleFunc("POST /api/v1/devsecops/gate/release", inTenant(s.gateRelease))
	mux.HandleFunc("GET /api/v1/devsecops/gate/config", inTenant(s.gateConfig))
	mux.HandleFunc("PUT /api/v1/devsecops/gate/policies/{env}", inTenant(s.gateSavePolicy))
	mux.HandleFunc("GET /api/v1/devsecops/gate/policies/{env}/history", inTenant(s.gatePolicyHistory))
	mux.HandleFunc("DELETE /api/v1/devsecops/gate/policies/{env}", inTenant(s.gateDeletePolicy))
	mux.HandleFunc("PUT /api/v1/devsecops/gate/approvers", inTenant(s.gateSaveApprovers))
	mux.HandleFunc("PUT /api/v1/devsecops/gate/evidence-map", inTenant(s.gateSaveEvidenceMap))
	mux.HandleFunc("GET /api/v1/devsecops/gate/decisions", inTenant(s.gateDecisions))
	mux.HandleFunc("POST /api/v1/devsecops/gate/overrides", inTenant(s.gateRequestOverride))
	mux.HandleFunc("POST /api/v1/devsecops/gate/overrides/{id}/revoke", inTenant(s.gateRevokeOverride))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/gate", inTenant(s.gatePanel))
}

type gateBody struct {
	Format string `json:"format"`
	// Application: codice del catalogo (API-CLI) o chiave (ARC-5). Service può bastare.
	Application string `json:"application"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Change      string `json:"change"`
	Request     string `json:"request"`
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	Digest      string `json:"digest"`
	// At: solo per l'anteprima e per l'override dalla simulazione: l'istante da simulare (RFC 3339).
	At string `json:"at"`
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

// gateDecide è la chiamata della pipeline: 200 con pass o warn, 409 con fail (stesso corpo).
func (s *Server) gateDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in gateBody
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	var out *devsecops.GateOutcome
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.dso.Decide(r.Context(), tx, actorOf(r, p), in.input())
		out.In(i18n.Lang(langCtx(r.Context(), tx, p))) // la decisione è già registrata: qui cambia solo la risposta
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	// Il client di integrazione legge la decisione anche nel conflitto.
	res := struct {
		*Problem
		Format string `json:"format"`
		*devsecops.GateOutcome
	}{nil, contract.Version, out}
	if out.Result == "fail" {
		p := completeProblem(r, Problem{Status: http.StatusConflict, Code: "devsecops.gate_failed", Detail: out.Summary})
		res.Problem = &p
		writeProblemBody(w, p.Status, res)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// gatePreview: "cosa succederebbe ora", senza registrare nulla. Con "policy" valuta una bozza.
func (s *Server) gatePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		gateBody
		Policy *devsecops.GatePolicy `json:"policy"`
	}
	a := actorOf(r, p)
	if !a.Has(devsecops.PermRead) {
		writeProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+devsecops.PermRead, map[string]any{"perm": devsecops.PermRead})
		return
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		input, err := in.testInput()
		if err != nil {
			return nil, err
		}
		out, err := s.dso.Evaluate(r.Context(), tx, a, input, in.Policy)
		return out.In(i18n.Lang(langCtx(r.Context(), tx, p))), err
	})
}

// gateRelease: per le versioni di un rilascio, che cosa dice il gate di produzione e chi ha accettato di
// andare avanti senza il via libera pieno (pagine «Rilasci»).
func (s *Server) gateRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []devsecops.ReleaseGateItem `json:"items"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	// È una lettura fatta in POST: non si avvisano le pagine aperte (events.go).
	quiet(r)
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, can, err := s.dso.ReleaseGates(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in.Items)
		return map[string]any{"items": items, "can_configure": can}, err
	})
}

func (s *Server) gateConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.GateConfig(langCtx(r.Context(), tx, p), tx, actorOf(r, p))
	})
}

func (s *Server) gateSavePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.GatePolicy
	if !decodeJSON(w, r, &in) {
		return
	}
	s.submitJSON(w, r, p, vGatePolicy, gateEnv(r), in, http.StatusOK)
}

func (s *Server) gatePolicyHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		items, err := s.dso.GatePolicyHistory(r.Context(), tx, actorOf(r, p), gateEnv(r), page)
		return historyResult(items, page), err
	})
}

func (s *Server) gateDeletePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.submitJSON(w, r, p, vGatePolicyDelete, gateEnv(r), struct{}{}, http.StatusNoContent)
}

func (s *Server) gateSaveApprovers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Approvers []devsecops.GateApprover `json:"approvers"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	s.submitJSON(w, r, p, vGateApprovers, "", in, http.StatusOK)
}

func (s *Server) gateSaveEvidenceMap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []devsecops.EvidenceMapItem `json:"items"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	s.submitJSON(w, r, p, vGateEvidence, "", in, http.StatusOK)
}

func (s *Server) gateDecisions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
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
		items, err := s.dso.Decisions(langCtx(r.Context(), tx, p), tx, actorOf(r, p), devsecops.DecisionFilter{
			Application: q.Get("application"), Request: q.Get("request"), Change: q.Get("change"), Result: q.Get("result"), Limit: limit, Page: page})
		if page != nil {
			return map[string]any{"items": items, "page": page}, err
		}
		return map[string]any{"items": items}, err
	})
}

func (s *Server) gateRequestOverride(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
		Hours    int    `json:"hours"`
		// Senza decision: la simulazione da cui si chiede l'override (applicazione, ambiente, versione, change, istante).
		Test *gateBody `json:"test"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if in.Decision == "" && in.Test != nil {
			input, err := in.Test.testInput()
			if err != nil {
				return nil, err
			}
			return s.dso.RequestOverrideFor(r.Context(), tx, actorOf(r, p), input, in.Reason, in.Hours)
		}
		return s.dso.RequestOverride(r.Context(), tx, actorOf(r, p), in.Decision, in.Reason, in.Hours)
	})
}

func (s *Server) gateRevokeOverride(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.dso.RevokeOverride(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) gatePanel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		var page *devsecops.GatePage
		var overrides *devsecops.HistoryPage
		if r.URL.Query().Has("offset") {
			offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			oo, _ := strconv.Atoi(r.URL.Query().Get("override_offset"))
			page = &devsecops.GatePage{Offset: offset, Compact: true}
			overrides = &devsecops.HistoryPage{Limit: 15, Offset: oo}
		}
		return s.dso.GatePanelPage(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), page, overrides)
	})
}

// gateEnv è la chiave dell'oggetto per i quattro occhi: l'ambiente scritto come lo salva il modulo.
func gateEnv(r *http.Request) string { return strings.ToLower(strings.TrimSpace(r.PathValue("env"))) }
