package devsecops

import (
	"context"
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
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

func (s *Server) devsecopsOpsRoutes(mux *http.ServeMux) {
	if s.DevSecOps == nil {
		return
	}
	ops := s.newOps()
	bind := func(fn func(*devsecops.Ops, http.ResponseWriter, *http.Request, *auth.Principal)) func(http.ResponseWriter, *http.Request, *auth.Principal) {
		return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) { fn(ops, w, r, p) }
	}
	h := func(fn func(*devsecops.Ops, http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
		return shared.InTenant(bind(fn))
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
	mux.HandleFunc("POST /api/v1/devsecops/ops/requests/{id}/status", shared.Can(rbac.DevsecopsWrite, bind(s.opsStatus)))
	// Portale del fornitore: solo le applicazioni affidate (suppliers.go, supplierExact).
	mux.HandleFunc("GET /api/v1/supplier-portal/ops/availability", h(s.supplierOpsAvailability))
	mux.HandleFunc("GET /api/v1/supplier-portal/ops/requests", h(s.supplierOpsList))
	mux.HandleFunc("POST /api/v1/supplier-portal/ops/requests", h(s.supplierOpsRequest))
}

// newOps prepara le operazioni con i motori dei connettori; il motore simulato (che non chiama
// nessuno) c'è solo in sviluppo e nella demo.
func (s *Server) newOps() *devsecops.Ops {
	engines := map[string]devsecops.OpsEngine{}
	var box *secretbox.Box
	if s.GitHub != nil {
		engines["github"] = ghOpsEngine{s.GitHub}
		box = s.GitHub.SecretBox()
	}
	if s.GitLab != nil {
		engines["gitlab"] = glOpsEngine{s.GitLab}
	}
	if s.Gitea != nil {
		engines["gitea"] = gtOpsEngine{s.Gitea}
		if box == nil {
			box = s.Gitea.SecretBox()
		}
	}
	if s.Dev {
		engines["simulated"] = devsecops.SimulatedEngine{}
	}
	return s.DevSecOps.NewOps(box, engines)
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

// FileSHA legge lo SHA del file del workflow al ref con la credenziale di lettura; ErrOpsFileMissing se GitHub risponde 404.
func (e ghOpsEngine) FileSHA(ctx context.Context, c devsecops.OpsCall) (string, error) {
	sha, err := e.gh.WorkflowFileSHA(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref)
	return fileMissing(sha, err, ghapi.IsNotFound)
}

// Dispatch avvia il workflow con il token di avvio dell'azione o, se è vuoto, con la App «azioni» dell'integrazione; il link porta alle esecuzioni del workflow, perché GitHub non dice quale ne è nata.
func (e ghOpsEngine) Dispatch(ctx context.Context, c devsecops.OpsCall) (devsecops.OpsRun, error) {
	u, err := e.gh.DispatchWorkflow(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref, c.Token, c.Inputs)
	return devsecops.OpsRun{URL: u}, err
}

type glOpsEngine struct{ gl *glconn.Service }

// FileSHA legge lo SHA del file della pipeline al ref; ErrOpsFileMissing se GitLab risponde 404.
func (e glOpsEngine) FileSHA(ctx context.Context, c devsecops.OpsCall) (string, error) {
	sha, err := e.gl.PipelineFileSHA(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref)
	return fileMissing(sha, err, glapi.IsNotFound)
}

// Dispatch avvia la pipeline GitLab con il token di trigger (obbligatorio) e restituisce identificativo e link della pipeline creata.
func (e glOpsEngine) Dispatch(ctx context.Context, c devsecops.OpsCall) (devsecops.OpsRun, error) {
	id, u, err := e.gl.TriggerPipeline(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Ref, c.Token, c.Inputs)
	return devsecops.OpsRun{ID: id, URL: u}, err
}

type gtOpsEngine struct{ gt *gtconn.Service }

// FileSHA legge lo SHA del file del workflow al ref; ErrOpsFileMissing se Gitea risponde 404.
func (e gtOpsEngine) FileSHA(ctx context.Context, c devsecops.OpsCall) (string, error) {
	sha, err := e.gt.WorkflowFileSHA(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref)
	return fileMissing(sha, err, giteaapi.IsNotFound)
}

// Dispatch avvia il workflow su Gitea con il token di avvio dell'azione (obbligatorio: Gitea non ha una App che lo sostituisca) e restituisce il link alle esecuzioni.
func (e gtOpsEngine) Dispatch(ctx context.Context, c devsecops.OpsCall) (devsecops.OpsRun, error) {
	u, err := e.gt.DispatchWorkflow(ctx, c.TenantID, c.IntegrationID, c.Repository, c.Workflow, c.Ref, c.Token, c.Inputs)
	return devsecops.OpsRun{URL: u}, err
}

// opsRunner apre le transazioni della richiesta nel tenant di chi chiama.
func (s *Server) opsRunner(p *auth.Principal) devsecops.TxRunner {
	return func(ctx context.Context, readOnly bool, fn func(pgx.Tx) error) error {
		return s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: readOnly}, fn)
	}
}

// opsCatalog legge il catalogo delle azioni operative consentite (per esempio avviare un workflow di
// pipeline).
func (s *Server) opsCatalog(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.Catalog(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// opsCreateAction aggiunge un'azione al catalogo delle azioni operative (201). Solo chi cura la sicurezza.
func (s *Server) opsCreateAction(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.OpsActionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return o.SaveAction(r.Context(), tx, shared.ActorOf(r, p), "", in)
	})
}

// opsUpdateAction modifica un'azione del catalogo delle azioni operative. Solo chi cura la sicurezza.
func (s *Server) opsUpdateAction(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.OpsActionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.SaveAction(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// opsCheckAction legge lo SHA attuale del file dell'azione per i servizi su cui vale (al massimo 100) e lo
// ricorda, così la sicurezza vede quali contenuti approvare. Solo chi cura la sicurezza.
func (s *Server) opsCheckAction(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	v, err := o.CheckAction(r.Context(), s.opsRunner(p), p.TenantID, shared.ActorOf(r, p), r.PathValue("id"))
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, v)
}

// opsApprove approva uno SHA del file di un'azione: solo il contenuto approvato può essere avviato. Solo chi
// cura la sicurezza.
func (s *Server) opsApprove(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		SHA  string `json:"sha"`
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.ApproveSHA(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.SHA, in.Note)
	})
}

// opsRevoke toglie l'approvazione di uno SHA di un'azione; le richieste su quel contenuto si bloccano. Solo
// chi cura la sicurezza.
func (s *Server) opsRevoke(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		SHA string `json:"sha"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.RevokeSHA(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.SHA)
	})
}

// opsSaveSettings salva i limiti delle azioni operative. Solo chi cura la sicurezza.
func (s *Server) opsSaveSettings(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.OpsSettings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.SaveSettings(r.Context(), tx, shared.ActorOf(r, p), in)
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

// opsAvailability calcola lo stato del pulsante di un'azione operativa per un servizio o una vulnerabilità: se
// si può chiedere ora e, in caso contrario, perché.
func (s *Server) opsAvailability(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.Availability(r.Context(), tx, shared.ActorOf(r, p), devsecops.OpsScope{}, opsInputOf(r))
	})
}

// opsReady: quali azioni si possono chiedere adesso, per servizio.
func (s *Server) opsReady(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		m, err := o.Ready(r.Context(), tx, shared.ActorOf(r, p))
		return servicesOut{Services: m}, err
	})
}

// opsList elenca le richieste di azioni operative, le più recenti prima, con i filtri indicati nella query.
func (s *Server) opsList(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.List(r.Context(), tx, shared.ActorOf(r, p), opsFilterOf(r))
	})
}

// opsGet legge una richiesta di azione operativa per identificativo o numero (OP-n).
func (s *Server) opsGet(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.Get(r.Context(), tx, shared.ActorOf(r, p), devsecops.OpsScope{}, r.PathValue("id"))
	})
}

// opsDo registra e avvia la richiesta: 202 se è nuova, 200 se era già in corso (la stessa).
func (s *Server) opsDo(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal, a engine.Actor, scope devsecops.OpsScope) {
	var in devsecops.OpsRequestInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	x, err := o.RequestOperation(r.Context(), s.opsRunner(p), p.TenantID, a, scope, in)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	status := http.StatusAccepted
	if x.Deduplicated {
		status = http.StatusOK
	}
	shared.WriteJSON(w, status, x)
}

// opsRequest registra e avvia una richiesta di azione operativa. Risponde 202 se la richiesta è nuova, 200 se
// la stessa richiesta era già in corso.
func (s *Server) opsRequest(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.opsDo(o, w, r, p, shared.ActorOf(r, p), devsecops.OpsScope{})
}

// opsStatus registra lo stato di avanzamento di una richiesta di azione operativa; lo chiama il CI con un token che ha `devsecops.write`.
func (s *Server) opsStatus(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.OpsStatusInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return o.ReportStatus(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) supplierOpsScope(r *http.Request, p *auth.Principal) (devsecops.OpsScope, error) {
	scope := devsecops.OpsScope{Supplier: true}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		scope.Apps, err = shared.PerimeterOf(r.Context(), tx, p.MemberID)
		return err
	})
	return scope, err
}

// supplierOpsAvailability calcola lo stato del pulsante di un'azione operativa per un fornitore, limitato alle
// applicazioni che gli sono affidate. Solo per i fornitori.
func (s *Server) supplierOpsAvailability(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		apps, err := shared.PerimeterOf(r.Context(), tx, p.MemberID)
		if err != nil {
			return nil, err
		}
		return o.Availability(r.Context(), tx, shared.SupplierActor(r, p, false), devsecops.OpsScope{Supplier: true, Apps: apps}, opsInputOf(r))
	})
}

// supplierOpsList elenca le richieste di azioni operative del fornitore, limitate alle applicazioni che gli
// sono affidate. Solo per i fornitori.
func (s *Server) supplierOpsList(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		apps, err := shared.PerimeterOf(r.Context(), tx, p.MemberID)
		if err != nil {
			return nil, err
		}
		fl := opsFilterOf(r)
		fl.Scoped, fl.Apps = true, apps
		return o.List(r.Context(), tx, shared.SupplierActor(r, p, false), fl)
	})
}

// supplierOpsRequest registra e avvia una richiesta di azione operativa a nome di un fornitore, per le
// applicazioni che gli sono affidate. Risponde 202 se è nuova, 200 se era già in corso. Solo per i fornitori.
func (s *Server) supplierOpsRequest(o *devsecops.Ops, w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	scope, err := s.supplierOpsScope(r, p)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	s.opsDo(o, w, r, p, shared.SupplierActor(r, p, true), scope)
}
