package api

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/strictjson"
)

// DevSecOps: API di push per le pipeline, con un
// token API e il permesso devsecops.write, e le letture del pannello, della panoramica e della
// configurazione. Esempi curl in docs/devsecops-api.md.

// maxPushBody è il limite di un invio: le SBOM delle immagini arrivano a qualche MB (anche
// compresse con Content-Encoding: gzip; il limite vale anche sul contenuto decompresso).
const maxPushBody = 32 << 20

func (s *Server) devsecopsRoutes(mux *http.ServeMux) {
	s.proofRoutes(mux)
	// Una pipeline scrive con devsecops.write sull'organizzazione o su alcune unità: in quel caso solo per
	// i servizi delle applicazioni di quelle unità (pushJSON).
	push := func(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
		return inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
			if !p.Can(rbac.DevsecopsWrite) && len(p.UnitPermissions[rbac.DevsecopsWrite]) == 0 {
				writeProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+rbac.DevsecopsWrite, map[string]any{"perm": rbac.DevsecopsWrite})
				return
			}
			h(w, r, p)
		})
	}
	mux.HandleFunc("POST /api/v1/devsecops/pipeline-checks", can(rbac.DevsecopsWrite, s.pipelineCheck))
	mux.HandleFunc("GET /api/v1/devsecops/pipeline-checks", can(rbac.ElementRead, s.pipelineChecks))
	mux.HandleFunc("POST /api/v1/devsecops/services", inTenant(s.dsoPushService))
	mux.HandleFunc("POST /api/v1/devsecops/check-runs", push(s.dsoPushCheckRun))
	mux.HandleFunc("POST /api/v1/devsecops/service-inventories", can(rbac.DevsecopsWrite, s.dsoPushInventory))
	mux.HandleFunc("POST /api/v1/devsecops/releases", push(s.dsoPushRelease))
	mux.HandleFunc("POST /api/v1/devsecops/deployments", push(s.dsoPushDeployment))
	mux.HandleFunc("POST /api/v1/devsecops/sboms", push(s.dsoPushSBOM))
	mux.HandleFunc("POST /api/v1/devsecops/vuln-reports", push(s.dsoPushVulnReport))
	mux.HandleFunc("POST /api/v1/devsecops/commits", push(s.dsoPushCommits))
	mux.HandleFunc("POST /api/v1/devsecops/branches", push(s.dsoPushBranches))
	mux.HandleFunc("POST /api/v1/devsecops/findings", push(s.dsoPushFindings))
	mux.HandleFunc("POST /api/v1/devsecops/lifecycles", push(s.dsoPushLifecycle))
	// Letture e configurazione (interfaccia).
	mux.HandleFunc("GET /api/v1/devsecops/overview", inTenant(s.dsoOverview))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/panel", inTenant(s.dsoPanel))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/third-party", inTenant(s.dsoThirdParty))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/pipelines", inTenant(s.dsoPipelines))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/context", inTenant(s.dsoContext))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/sources", inTenant(s.applicationSources))
	mux.HandleFunc("PUT /api/v1/devsecops/elements/{ref}/sources", inTenant(s.applicationSources))
	mux.HandleFunc("GET /api/v1/devsecops/github/source-candidates", adminSession(s.sourceCandidates))
	mux.HandleFunc("GET /api/v1/elements/{ref}/commits", inTenant(s.dsoElementCommits))
	mux.HandleFunc("GET /api/v1/devsecops/services/{id}", inTenant(s.dsoService))
	mux.HandleFunc("PATCH /api/v1/devsecops/services/{id}", inTenant(s.dsoUpdateService))
	mux.HandleFunc("GET /api/v1/devsecops/config", inTenant(s.dsoConfig))
	// «Prepara le vulnerabilità» dice che cosa manca a ogni applicazione per riceverle (collegamento, scansioni,
	// azioni): non mostra vulnerabilità, quindi non chiede la loro lettura.
	mux.HandleFunc("GET /api/v1/devsecops/vuln/prepare", inTenant(s.dsoVulnPrepare))
	mux.HandleFunc("PUT /api/v1/devsecops/config/settings", inTenant(s.dsoSaveSettings))
	mux.HandleFunc("PATCH /api/v1/devsecops/environments/{id}", inTenant(s.dsoUpdateEnvironment))
	mux.HandleFunc("PATCH /api/v1/devsecops/changes/{id}", inTenant(s.dsoUpdateChange))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/installations", inTenant(s.dsoInstallations))
	mux.HandleFunc("POST /api/v1/devsecops/elements/{ref}/join", inTenant(s.dsoJoinProduct))
	mux.HandleFunc("POST /api/v1/devsecops/installations", inTenant(s.dsoNewInstallation))
	mux.HandleFunc("PATCH /api/v1/devsecops/installations/{id}", inTenant(s.dsoUpdateInstallation))
}

// decodePush legge un invio della pipeline: JSON (anche gzip), fino a maxPushBody, con il
// campo "format" del contratto. I campi sconosciuti si ignorano: il contratto cresce per
// aggiunte e una pipeline più nuova non deve fallire su una versione di Regia più vecchia.
func decodePush(w http.ResponseWriter, r *http.Request, dst any, format *string) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: application/json")
		return false
	}
	var body io.Reader = http.MaxBytesReader(w, r.Body, maxPushBody)
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Content-Encoding")), "gzip") {
		gz, err := gzip.NewReader(body)
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, "request.invalid_gzip", "corpo gzip non valido")
			return false
		}
		defer gz.Close()
		body = io.LimitReader(gz, 2*maxPushBody+1)
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", fmt.Sprintf("invio troppo grande (massimo %d MB)", maxPushBody>>20))
		} else {
			writeProblem(w, r, http.StatusBadRequest, "request.invalid_body", "corpo della richiesta illeggibile")
		}
		return false
	}
	if len(raw) > 2*maxPushBody {
		writeProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", fmt.Sprintf("invio troppo grande (massimo %d MB decompressi)", (2*maxPushBody)>>20))
		return false
	}
	if err := strictjson.Unmarshal(raw, dst); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "request.invalid_json", fmt.Sprintf("JSON non valido: %v", err))
		return false
	}
	if *format != contract.Version {
		writeProblem(w, r, http.StatusUnprocessableEntity, "devsecops.format", fmt.Sprintf("serve \"format\": %q", contract.Version))
		return false
	}
	attachReceiptMetadata(r, raw)
	return true
}

// pushJSON esegue l'invio nella transazione del tenant: 202 se ha cambiato qualcosa, 200 se
// era già stato ricevuto identico.
func (s *Server) pushJSON(w http.ResponseWriter, r *http.Request, p *auth.Principal, fn func(tx pgx.Tx) (*devsecops.Receipt, error)) {
	var rc *devsecops.Receipt
	var receipt *pushReceipt
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		rc, err = fn(tx)
		if err == nil {
			err = servicePermitted(r.Context(), tx, p, rc.ServiceID)
		}
		if err == nil && rc.ServiceID != "" {
			receipt, err = recordReceipt(r.Context(), tx, rc)
		}
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	status := http.StatusAccepted
	if !rc.Changed {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"format": contract.Version, "result": rc, "receipt": receipt})
}

// servicePermitted: chi ha devsecops.write solo su alcune unità scrive per i servizi delle applicazioni di
// quelle unità; altrimenti la transazione si annulla con un rifiuto.
func servicePermitted(ctx context.Context, tx pgx.Tx, p *auth.Principal, serviceID string) error {
	if p.Can(rbac.DevsecopsWrite) {
		return nil
	}
	var unit *string
	if serviceID != "" {
		var err error
		if unit, err = devsecops.ServiceUnit(ctx, tx, serviceID); err != nil {
			return err
		}
	}
	if unit != nil && slices.Contains(p.UnitPermissions[rbac.DevsecopsWrite], *unit) {
		return nil
	}
	return engine.ErrForbidden
}

func (s *Server) dsoPushService(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.Service
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	a := actorOf(r, p)
	switch {
	case p.TokenID == "" && devsecops.CanConfigure(a):
		// Dall'interfaccia: servizio censito, non ancora sulla pipeline; associazione manuale.
		tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
			return s.dso.CreatePlannedService(r.Context(), tx, a, in.Service)
		})
	case p.Can(rbac.DevsecopsWrite):
		tenantJSON(s, w, r, p, false, http.StatusAccepted, func(tx pgx.Tx) (any, error) {
			v, err := s.dso.RegisterService(r.Context(), tx, a, in.Service, "pipeline")
			return map[string]any{"format": contract.Version, "result": v}, err
		})
	default:
		writeProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+rbac.DevsecopsWrite, map[string]any{"perm": rbac.DevsecopsWrite})
	}
}

// dsoPushCommits: commit di una pipeline senza connettore, legati agli elementi che citano.
func (s *Server) dsoPushCommits(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format  string            `json:"format"`
		Service contract.Service  `json:"service"`
		Commits []contract.Commit `json:"commits"`
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushCommits(r.Context(), tx, actorOf(r, p), in.Service, in.Commits)
	})
}

func (s *Server) dsoPushCheckRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.CheckRun
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushCheckRun(r.Context(), tx, actorOf(r, p), in.CheckRun)
	})
}

// dsoPushInventory riceve l'elenco completo dei servizi che una fonte dichiara di gestire.
func (s *Server) dsoPushInventory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		devsecops.ServiceInventory
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.SyncInventory(r.Context(), tx, actorOf(r, p), in.ServiceInventory)
	})
}

func (s *Server) dsoPushRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.Release
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushRelease(r.Context(), tx, actorOf(r, p), in.Release)
	})
}

func (s *Server) dsoPushDeployment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.Deployment
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushDeployment(r.Context(), tx, actorOf(r, p), in.Deployment)
	})
}

// dsoPushSBOM: "format" è quello del contratto; il formato della SBOM (cyclonedx, spdx) si
// riconosce dal documento o si indica con "sbom_format".
func (s *Server) dsoPushSBOM(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format     string           `json:"format"`
		SBOMFormat string           `json:"sbom_format"`
		Service    contract.Service `json:"service"`
		Version    string           `json:"version"`
		Digest     string           `json:"digest"`
		Document   json.RawMessage  `json:"document"`
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushSBOM(r.Context(), tx, actorOf(r, p), contract.SBOM{Service: in.Service, Version: in.Version, Digest: in.Digest,
			Format: in.SBOMFormat, Document: in.Document})
	})
}

// dsoPushVulnReport: le vulnerabilità del contratto, oppure "report" con l'output JSON di
// grype o di trivy così com'è.
func (s *Server) dsoPushVulnReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string          `json:"format"`
		Report json.RawMessage `json:"report"`
		contract.VulnReport
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	if len(in.Report) > 0 && string(in.Report) != "null" {
		vs, scanner, err := devsecops.ParseScannerReport(strings.ToLower(in.Scanner), in.Report)
		if err != nil {
			writeProblem(w, r, http.StatusUnprocessableEntity, "devsecops.report", err.Error())
			return
		}
		in.Vulnerabilities = append(in.Vulnerabilities, vs...)
		if in.Scanner == "" {
			in.Scanner = scanner
		}
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushVulnReport(r.Context(), tx, actorOf(r, p), in.VulnReport)
	})
}

func (s *Server) dsoOverview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.Overview(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) dsoPanel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if r.URL.Query().Get("section") == "changes" {
			page := historyPage(r)
			if page == nil {
				page = &devsecops.HistoryPage{}
			}
			items, err := s.dso.PanelChanges(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("group"), page)
			return historyResult(items, page), err
		}
		return s.dso.ProductionPanel(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("summary") == "1")
	})
}

// dsoThirdParty: la scheda per il software di terze parti (aggiornamenti, correzioni a monte, dove stanno le vulnerabilità).
func (s *Server) dsoThirdParty(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.ThirdPartySheet(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

// dsoPipelines: le pipeline dei servizi di un'applicazione (workflow e controlli osservati).
func (s *Server) dsoPipelines(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.ApplicationPipelines(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

// dsoContext: il contesto dell'applicazione (repository, servizi, ultimo rilascio, produzione, vulnerabilità).
func (s *Server) dsoContext(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.ApplicationContext(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

// dsoElementCommits: i commit che citano l'elemento (chiave nel messaggio o nella PR) e il rilascio che
// li contiene. Vale la visibilità dell'elemento: chi non lo vede, per lui non esiste (404).
func (s *Server) dsoElementCommits(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return &devsecops.ElementCommits{Commits: []devsecops.ElementCommit{}}, nil
		}
		el, err := s.eng.Get(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.dso.ElementCommitsOf(r.Context(), tx, el.ID)
	})
}

func (s *Server) dsoService(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.ServiceHistory(r.Context(), tx, actorOf(r, p), r.PathValue("id"), historyPage(r))
	})
}

func (s *Server) dsoUpdateService(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ServiceInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.UpdateService(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) dsoInstallations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.Installations(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) dsoJoinProduct(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.JoinInput
	if !decodeJSON(w, r, &in) {
		return
	}
	// L'anteprima non cambia nulla: non è una modifica da annunciare alle pagine aperte.
	if in.DryRun {
		quiet(r)
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.JoinProduct(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) dsoNewInstallation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.NewInstallation
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.dso.DeclareInstallation(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) dsoUpdateInstallation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.InstallationInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.UpdateInstallation(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) dsoConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if section := r.URL.Query().Get("section"); section != "" {
			page := historyPage(r)
			if page == nil {
				page = &devsecops.HistoryPage{}
			}
			items, err := s.dso.ConfigHistory(r.Context(), tx, actorOf(r, p), section, page)
			return historyResult(items, page), err
		}
		return s.dso.Config(r.Context(), tx, actorOf(r, p), r.URL.Query().Get("summary") == "1")
	})
}

func (s *Server) dsoSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.Settings
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.SaveSettings(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) dsoUpdateEnvironment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.EnvInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.dso.UpdateEnvironment(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) dsoUpdateChange(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ChangeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.UpdateChange(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoPushBranches: i rami e le pull request di un servizio.
func (s *Server) dsoPushBranches(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.BranchSet
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushBranches(r.Context(), tx, actorOf(r, p), in.BranchSet)
	})
}

// dsoPushFindings: segreti, errori nel codice e nella configurazione, licenze (SARIF o elenco semplice).
func (s *Server) dsoPushFindings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.CodeScan
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushCodeScan(r.Context(), tx, actorOf(r, p), in.CodeScan)
	})
}

// dsoPushLifecycle: il percorso dichiarato di un servizio.
func (s *Server) dsoPushLifecycle(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.Lifecycle
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.dso.PushLifecycle(r.Context(), tx, actorOf(r, p), in.Lifecycle)
	})
}

func (s *Server) pipelineCheck(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Environment string           `json:"environment"`
		Version     string           `json:"version"`
		Format      string           `json:"format"`
		Service     contract.Service `json:"service"`
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		check, err := devsecops.CheckPipeline(r.Context(), tx, in.Service, in.Environment, in.Version, p.TokenID != "")
		if err != nil {
			return nil, err
		}
		if p.TokenID == "" {
			return map[string]any{"validated": true, "recorded": false}, nil
		}
		return check, nil
	})
}
func (s *Server) pipelineChecks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := devsecops.RecentPipelineChecks(r.Context(), tx)
		return map[string]any{"items": items}, err
	})
}
