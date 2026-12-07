package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	gtconn "regia/internal/modules/devsecops/connectors/gitea"
	"regia/internal/modules/devsecops/connectors/gitea/giteaapi"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	glconn "regia/internal/modules/devsecops/connectors/gitlab"
	"regia/internal/modules/devsecops/connectors/gitlab/glapi"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/secretbox"
)

// Operazioni idempotenti fuori produzione (DevSecOps, passo 4; internal/modules/devsecops/ops.go):
// Regia avvia nel CI solo le azioni del catalogo («Rilancia l'analisi», «Prepara la correzione»),
// sui file approvati dalla sicurezza, con una credenziale di avvio separata, mai in produzione.
// Le persone chiedono dall'interfaccia (il team sulle sue applicazioni, la sicurezza ovunque, il
// fornitore dal suo portale); il CI aggiorna lo stato dell'esecuzione con un token
// devsecops.write. Solo la sicurezza gestisce il catalogo, gli SHA approvati e i limiti.

func (s *Server) devsecopsOpsRoutes(mux *http.ServeMux) {
	if s.dso == nil {
		return
	}
	ops := s.newOps()
	h := func(fn func(*devsecops.Ops, http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
		return inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) { fn(ops, w, r, p) })
	}
	// Catalogo, approvazione degli SHA e limiti (la sicurezza; tutti leggono).
	mux.HandleFunc("GET /api/v1/devsecops/ops/catalog", h(s.opsCatalog))
	mux.HandleFunc("POST /api/v1/devsecops/ops/catalog", h(s.opsCreateAction))
	mux.HandleFunc("PATCH /api/v1/devsecops/ops/catalog/{id}", h(s.opsUpdateAction))
	mux.HandleFunc("POST /api/v1/devsecops/ops/catalog/{id}/check", h(s.opsCheckAction))
	mux.HandleFunc("POST /api/v1/devsecops/ops/catalog/{id}/approve", h(s.opsApprove))
	mux.HandleFunc("POST /api/v1/devsecops/ops/catalog/{id}/revoke", h(s.opsRevoke))
	mux.HandleFunc("PUT /api/v1/devsecops/ops/settings", h(s.opsSaveSettings))
	// Pulsanti, richieste e cronologia.
	mux.HandleFunc("GET /api/v1/devsecops/ops/availability", h(s.opsAvailability))
	mux.HandleFunc("GET /api/v1/devsecops/ops/ready", h(s.opsReady))
	mux.HandleFunc("GET /api/v1/devsecops/ops/requests", h(s.opsList))
	mux.HandleFunc("POST /api/v1/devsecops/ops/requests", h(s.opsRequest))
	mux.HandleFunc("GET /api/v1/devsecops/ops/requests/{id}", h(s.opsGet))
	// Il CI dice a che punto è l'esecuzione (token con devsecops.write).
	mux.HandleFunc("POST /api/v1/devsecops/ops/requests/{id}/status", can(rbac.DevsecopsWrite, func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		s.opsStatus(ops, w, r, p)
	}))
	// Portale del fornitore: solo le applicazioni affidate (fornitori.go, supplierExact).
	mux.HandleFunc("GET /api/v1/supplier-portal/ops/availability", h(s.supplierOpsAvailability))
	mux.HandleFunc("GET /api/v1/supplier-portal/ops/requests", h(s.supplierOpsList))
	mux.HandleFunc("POST /api/v1/supplier-portal/ops/requests", h(s.supplierOpsRequest))
}

// newOps prepara le operazioni con i motori dei connettori; il motore simulato (che non chiama
// nessuno) c'è solo in sviluppo e nella demo.
func (s *Server) newOps() *devsecops.Ops {
	engines := map[string]devsecops.OpsEngine{}
	var box *secretbox.Box
	if s.gh != nil {
		engines["github"] = ghOpsEngine{s.gh}
		box = s.gh.SecretBox()
	}
	if s.gl != nil {
		engines["gitlab"] = glOpsEngine{s.gl}
	}
	if s.gt != nil {
		engines["gitea"] = gtOpsEngine{s.gt}
		if box == nil {
			box = s.gt.SecretBox()
		}
	}
	if s.dev {
		engines["simulated"] = devsecops.SimulatedEngine{}
	}
	return s.dso.NewOps(box, engines)
}

type ghOpsEngine struct{ gh *ghconn.Service }

// fileMissing: il 404 sul file del workflow vuol dire «il file non c'è nel repository» (o
// l'integrazione non vede il repository): non è un guasto, e la pagina lo dice a parte.
func fileMissing(sha string, err error, notFound func(error) bool) (string, error) {
	if err != nil && notFound(err) {
		return "", devsecops.ErrOpsFileMissing
	}
	return sha, err
}

func (e ghOpsEngine) FileSHA(ctx context.Context, c devsecops.OpsCall) (string, error) {
	sha, err := e.gh.WorkflowFileSHA(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref)
	return fileMissing(sha, err, ghapi.IsNotFound)
}

func (e ghOpsEngine) Dispatch(ctx context.Context, c devsecops.OpsCall) (devsecops.OpsRun, error) {
	u, err := e.gh.DispatchWorkflow(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref, c.Token, c.Inputs)
	return devsecops.OpsRun{URL: u}, err
}

type glOpsEngine struct{ gl *glconn.Service }

func (e glOpsEngine) FileSHA(ctx context.Context, c devsecops.OpsCall) (string, error) {
	sha, err := e.gl.PipelineFileSHA(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref)
	return fileMissing(sha, err, glapi.IsNotFound)
}

func (e glOpsEngine) Dispatch(ctx context.Context, c devsecops.OpsCall) (devsecops.OpsRun, error) {
	id, u, err := e.gl.TriggerPipeline(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Ref, c.Token, c.Inputs)
	return devsecops.OpsRun{ID: id, URL: u}, err
}

type gtOpsEngine struct{ gt *gtconn.Service }

func (e gtOpsEngine) FileSHA(ctx context.Context, c devsecops.OpsCall) (string, error) {
	sha, err := e.gt.WorkflowFileSHA(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref)
	return fileMissing(sha, err, giteaapi.IsNotFound)
}

func (e gtOpsEngine) Dispatch(ctx context.Context, c devsecops.OpsCall) (devsecops.OpsRun, error) {
	u, err := e.gt.DispatchWorkflow(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref, c.Token, c.Inputs)
	return devsecops.OpsRun{URL: u}, err
}

// opsRunner apre le transazioni della richiesta nel tenant di chi chiama.
func (s *Server) opsRunner(p *auth.Principal) devsecops.TxRunner {
	return func(ctx context.Context, readOnly bool, fn func(pgx.Tx) error) error {
		return s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: readOnly}, fn)
	}
}

func (s *Server) opsCatalog(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.Catalog(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) opsCreateAction(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.OpsActionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return o.SaveAction(r.Context(), tx, actorOf(r, p), "", in)
	})
}

func (s *Server) opsUpdateAction(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.OpsActionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.SaveAction(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) opsCheckAction(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	v, err := o.CheckAction(r.Context(), s.opsRunner(p), p.TenantID, actorOf(r, p), r.PathValue("id"))
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) opsApprove(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		SHA  string `json:"sha"`
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.ApproveSHA(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.SHA, in.Note)
	})
}

func (s *Server) opsRevoke(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		SHA string `json:"sha"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.RevokeSHA(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.SHA)
	})
}

func (s *Server) opsSaveSettings(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.OpsSettings
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.SaveSettings(r.Context(), tx, actorOf(r, p), in)
	})
}

func opsInputOf(r *http.Request) devsecops.OpsRequestInput {
	q := r.URL.Query()
	return devsecops.OpsRequestInput{Kind: q.Get("kind"), Service: q.Get("service"), Finding: q.Get("finding"), Environment: q.Get("environment"), Update: q.Get("update"),
		Branch: q.Get("branch")}
}

func opsFilterOf(r *http.Request) devsecops.OpsFilter {
	q := r.URL.Query()
	n := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
	return devsecops.OpsFilter{Status: q.Get("status"), Kind: q.Get("kind"), Service: q.Get("service"), Application: q.Get("application"),
		Finding: q.Get("finding"), Q: q.Get("q"), Limit: n("limit"), Offset: n("offset")}
}

func (s *Server) opsAvailability(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.Availability(r.Context(), tx, actorOf(r, p), devsecops.OpsScope{}, opsInputOf(r))
	})
}

// opsReady: quali azioni si possono chiedere adesso, per servizio.
func (s *Server) opsReady(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		m, err := o.Ready(r.Context(), tx, actorOf(r, p))
		return map[string]any{"services": m}, err
	})
}

func (s *Server) opsList(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.List(r.Context(), tx, actorOf(r, p), opsFilterOf(r))
	})
}

func (s *Server) opsGet(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.Get(r.Context(), tx, actorOf(r, p), devsecops.OpsScope{}, r.PathValue("id"))
	})
}

// opsDo registra e avvia la richiesta: 202 se è nuova, 200 se era già in corso (la stessa).
func (s *Server) opsDo(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal, a engine.Actor, scope devsecops.OpsScope) {
	var in devsecops.OpsRequestInput
	if !decodeJSON(w, r, &in) {
		return
	}
	x, err := o.RequestOperation(r.Context(), s.opsRunner(p), p.TenantID, a, scope, in)
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	status := http.StatusAccepted
	if x.Deduplicated {
		status = http.StatusOK
	}
	writeJSON(w, status, x)
}

func (s *Server) opsRequest(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.opsDo(o, w, r, p, actorOf(r, p), devsecops.OpsScope{})
}

func (s *Server) opsStatus(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.OpsStatusInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.ReportStatus(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

// ---------------------------------------------------------------------
// Portale del fornitore: le stesse operazioni, ristrette alle applicazioni affidate. Fuori dal
// perimetro tutto risponde 404, come il resto del portale.
// ---------------------------------------------------------------------

func (s *Server) supplierOpsScope(r *http.Request, p *auth.Principal) (devsecops.OpsScope, error) {
	scope := devsecops.OpsScope{Supplier: true}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		scope.Apps, err = perimeterOf(r.Context(), tx, p.MemberID)
		return err
	})
	return scope, err
}

func (s *Server) supplierOpsAvailability(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		apps, err := perimeterOf(r.Context(), tx, p.MemberID)
		if err != nil {
			return nil, err
		}
		return o.Availability(r.Context(), tx, supplierActor(r, p, false), devsecops.OpsScope{Supplier: true, Apps: apps}, opsInputOf(r))
	})
}

func (s *Server) supplierOpsList(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		apps, err := perimeterOf(r.Context(), tx, p.MemberID)
		if err != nil {
			return nil, err
		}
		fl := opsFilterOf(r)
		fl.Scoped, fl.Apps = true, apps
		return o.List(r.Context(), tx, supplierActor(r, p, false), fl)
	})
}

func (s *Server) supplierOpsRequest(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	scope, err := s.supplierOpsScope(r, p)
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	s.opsDo(o, w, r, p, supplierActor(r, p, true), scope)
}
