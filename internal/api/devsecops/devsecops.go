package devsecops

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

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/strictjson"
)

// MaxPushBody è il limite di un invio: le SBOM delle immagini arrivano a qualche MB (anche
// compresse con Content-Encoding: gzip; il limite vale anche sul contenuto decompresso).
const MaxPushBody = 32 << 20

func (s *Server) devsecopsRoutes(mux *http.ServeMux) {
	s.proofRoutes(mux)
	// Una pipeline scrive con devsecops.write sull'organizzazione o su alcune unità: in quel caso solo per
	// i servizi delle applicazioni di quelle unità (pushJSON).
	push := func(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
		return shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
			if !p.Can(rbac.DevsecopsWrite) && len(p.UnitPermissions[rbac.DevsecopsWrite]) == 0 {
				shared.WriteProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+rbac.DevsecopsWrite, map[string]any{"perm": rbac.DevsecopsWrite})
				return
			}
			h(w, r, p)
		})
	}
	mux.HandleFunc("POST /api/v1/devsecops/pipeline-checks", shared.Can(rbac.DevsecopsWrite, s.pipelineCheck))
	mux.HandleFunc("GET /api/v1/devsecops/pipeline-checks", shared.Can(rbac.ElementRead, s.pipelineChecks))
	mux.HandleFunc("POST /api/v1/devsecops/services", shared.InTenant(s.dsoPushService))
	mux.HandleFunc("POST /api/v1/devsecops/check-runs", push(s.dsoPushCheckRun))
	mux.HandleFunc("POST /api/v1/devsecops/service-inventories", shared.Can(rbac.DevsecopsWrite, s.dsoPushInventory))
	mux.HandleFunc("POST /api/v1/devsecops/releases", push(s.dsoPushRelease))
	mux.HandleFunc("POST /api/v1/devsecops/deployments", push(s.dsoPushDeployment))
	mux.HandleFunc("POST /api/v1/devsecops/sboms", push(s.dsoPushSBOM))
	mux.HandleFunc("POST /api/v1/devsecops/vuln-reports", push(s.dsoPushVulnReport))
	mux.HandleFunc("POST /api/v1/devsecops/commits", push(s.dsoPushCommits))
	mux.HandleFunc("POST /api/v1/devsecops/branches", push(s.dsoPushBranches))
	mux.HandleFunc("POST /api/v1/devsecops/findings", push(s.dsoPushFindings))
	mux.HandleFunc("POST /api/v1/devsecops/external-services", push(s.dsoPushExternalServices))
	mux.HandleFunc("POST /api/v1/devsecops/lifecycles", push(s.dsoPushLifecycle))
	// Letture e configurazione (interfaccia).
	mux.HandleFunc("GET /api/v1/devsecops/overview", shared.InTenant(s.dsoOverview))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/panel", shared.InTenant(s.dsoPanel))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/third-party", shared.InTenant(s.dsoThirdParty))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/pipelines", shared.InTenant(s.dsoPipelines))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/context", shared.InTenant(s.dsoContext))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/sources", shared.InTenant(s.applicationSources))
	mux.HandleFunc("PUT /api/v1/devsecops/elements/{ref}/sources", shared.InTenant(s.applicationSources))
	mux.HandleFunc("GET /api/v1/devsecops/github/source-candidates", shared.AdminSession(s.sourceCandidates))
	mux.HandleFunc("GET /api/v1/elements/{ref}/commits", shared.InTenant(s.dsoElementCommits))
	mux.HandleFunc("GET /api/v1/devsecops/services/{id}", shared.InTenant(s.dsoService))
	mux.HandleFunc("PATCH /api/v1/devsecops/services/{id}", shared.InTenant(s.dsoUpdateService))
	mux.HandleFunc("GET /api/v1/devsecops/config", shared.InTenant(s.dsoConfig))
	// «Prepara le vulnerabilità» dice che cosa manca a ogni applicazione per riceverle (collegamento, scansioni,
	// azioni): non mostra vulnerabilità, quindi non chiede la loro lettura.
	mux.HandleFunc("GET /api/v1/devsecops/vuln/prepare", shared.InTenant(s.dsoVulnPrepare))
	mux.HandleFunc("PUT /api/v1/devsecops/config/settings", shared.InTenant(s.dsoSaveSettings))
	mux.HandleFunc("PATCH /api/v1/devsecops/environments/{id}", shared.InTenant(s.dsoUpdateEnvironment))
	mux.HandleFunc("PATCH /api/v1/devsecops/changes/{id}", shared.InTenant(s.dsoUpdateChange))
	mux.HandleFunc("GET /api/v1/devsecops/elements/{ref}/installations", shared.InTenant(s.dsoInstallations))
	mux.HandleFunc("POST /api/v1/devsecops/elements/{ref}/join", shared.InTenant(s.dsoJoinProduct))
	mux.HandleFunc("POST /api/v1/devsecops/installations", shared.InTenant(s.dsoNewInstallation))
	mux.HandleFunc("PATCH /api/v1/devsecops/installations/{id}", shared.InTenant(s.dsoUpdateInstallation))
}

// decodePush legge un invio della pipeline: JSON (anche gzip), fino a maxPushBody, con il
// campo "format" del contratto. I campi sconosciuti si ignorano: il contratto cresce per
// aggiunte e una pipeline più nuova non deve fallire su una versione di Regia più vecchia.
func decodePush(w http.ResponseWriter, r *http.Request, dst any, format *string) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		shared.WriteProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: application/json")
		return false
	}
	var body io.Reader = http.MaxBytesReader(w, r.Body, MaxPushBody)
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Content-Encoding")), "gzip") {
		gz, err := gzip.NewReader(body)
		if err != nil {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_gzip", "corpo gzip non valido")
			return false
		}
		defer gz.Close()
		body = io.LimitReader(gz, 2*MaxPushBody+1)
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", fmt.Sprintf("invio troppo grande (massimo %d MB)", MaxPushBody>>20))
		} else {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_body", "corpo della richiesta illeggibile")
		}
		return false
	}
	if len(raw) > 2*MaxPushBody {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", fmt.Sprintf("invio troppo grande (massimo %d MB decompressi)", (2*MaxPushBody)>>20))
		return false
	}
	if err := strictjson.Unmarshal(raw, dst); err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_json", fmt.Sprintf("JSON non valido: %v", err))
		return false
	}
	if *format != contract.Version {
		shared.WriteProblem(w, r, http.StatusUnprocessableEntity, "devsecops.format", fmt.Sprintf("serve \"format\": %q", contract.Version))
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
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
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
		s.EngineError(w, r, err)
		return
	}
	status := http.StatusAccepted
	if !rc.Changed {
		status = http.StatusOK
	}
	shared.WriteJSON(w, status, receiptOut{Format: contract.Version, Receipt: receipt, Result: rc})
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

// dsoPushService censisce un servizio. Da una sessione di chi può configurare DevSecOps crea un servizio
// pianificato, non ancora sulla pipeline (201); con il permesso devsecops.write, di norma un token della
// pipeline, lo registra come fa la pipeline (202). Senza nessuno dei due risponde 403.
func (s *Server) dsoPushService(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.Service
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	a := shared.ActorOf(r, p)
	switch {
	case p.TokenID == "" && devsecops.CanConfigure(a):
		// Dall'interfaccia: servizio censito, non ancora sulla pipeline; associazione manuale.
		shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
			return s.DevSecOps.CreatePlannedService(r.Context(), tx, a, in.Service)
		})
	case p.Can(rbac.DevsecopsWrite):
		shared.TenantJSON(s.State, w, r, p, false, http.StatusAccepted, func(tx pgx.Tx) (any, error) {
			v, err := s.DevSecOps.RegisterService(r.Context(), tx, a, in.Service, "pipeline")
			return formatOut{Format: contract.Version, Result: v}, err
		})
	default:
		shared.WriteProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+rbac.DevsecopsWrite, map[string]any{"perm": rbac.DevsecopsWrite})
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
		return s.DevSecOps.PushCommits(r.Context(), tx, shared.ActorOf(r, p), in.Service, in.Commits)
	})
}

// dsoPushCheckRun riceve dalla pipeline l'esito dei controlli di un servizio. Risponde 202 se qualcosa è
// cambiato, 200 se era già stato ricevuto identico.
func (s *Server) dsoPushCheckRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.CheckRun
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.DevSecOps.PushCheckRun(r.Context(), tx, shared.ActorOf(r, p), in.CheckRun)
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
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SyncInventory(r.Context(), tx, shared.ActorOf(r, p), in.ServiceInventory)
	})
}

// dsoPushRelease riceve dalla pipeline un rilascio pubblicato o installato. Risponde 202 se qualcosa è
// cambiato, 200 se era già stato ricevuto identico.
func (s *Server) dsoPushRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.Release
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.DevSecOps.PushRelease(r.Context(), tx, shared.ActorOf(r, p), in.Release)
	})
}

// dsoPushDeployment riceve dalla pipeline l'esito di un deploy. Risponde 202 se qualcosa è cambiato, 200 se
// era già stato ricevuto identico.
func (s *Server) dsoPushDeployment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format string `json:"format"`
		contract.Deployment
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.DevSecOps.PushDeployment(r.Context(), tx, shared.ActorOf(r, p), in.Deployment)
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
		return s.DevSecOps.PushSBOM(r.Context(), tx, shared.ActorOf(r, p), contract.SBOM{Service: in.Service, Version: in.Version, Digest: in.Digest,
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
			shared.WriteProblem(w, r, http.StatusUnprocessableEntity, "devsecops.report", err.Error())
			return
		}
		in.Vulnerabilities = append(in.Vulnerabilities, vs...)
		if in.Scanner == "" {
			in.Scanner = scanner
		}
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		return s.DevSecOps.PushVulnReport(r.Context(), tx, shared.ActorOf(r, p), in.VulnReport)
	})
}

// dsoOverview restituisce il quadro d'insieme delle vulnerabilità per applicazione: indicatori, vulnerabilità
// critiche in produzione e riepiloghi. Serve il permesso di lettura.
func (s *Server) dsoOverview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Overview(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

// dsoPanel restituisce il pannello di produzione di un'applicazione; con summary=1 senza i rilasci raggruppati
// per change, che si leggono a pagine con section=changes (e group).
func (s *Server) dsoPanel(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if r.URL.Query().Get("section") == "changes" {
			page := historyPage(r)
			if page == nil {
				page = &devsecops.HistoryPage{}
			}
			items, err := s.DevSecOps.PanelChanges(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("group"), page)
			return historyResult(items, page), err
		}
		return s.DevSecOps.ProductionPanel(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("summary") == "1")
	})
}

// dsoThirdParty: la scheda per il software di terze parti (aggiornamenti, correzioni a monte, dove stanno le vulnerabilità).
func (s *Server) dsoThirdParty(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ThirdPartySheet(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// dsoPipelines: le pipeline dei servizi di un'applicazione (workflow e controlli osservati).
func (s *Server) dsoPipelines(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ApplicationPipelines(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// dsoContext: il contesto dell'applicazione (repository, servizi, ultimo rilascio, produzione, vulnerabilità).
func (s *Server) dsoContext(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ApplicationContext(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// dsoElementCommits: i commit che citano l'elemento (chiave nel messaggio o nella PR) e il rilascio che
// li contiene. Vale la visibilità dell'elemento: chi non lo vede, per lui non esiste (404).
func (s *Server) dsoElementCommits(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return &devsecops.ElementCommits{Commits: []devsecops.ElementCommit{}}, nil
		}
		el, err := s.Engine.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.DevSecOps.ElementCommitsOf(r.Context(), tx, el.ID)
	})
}

// dsoService legge un servizio e i suoi rilasci, dal più recente, a pagine.
func (s *Server) dsoService(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ServiceHistory(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), historyPage(r))
	})
}

// dsoUpdateService modifica un servizio: assegna il referente di uno in attesa, lo archivia o ripristina, lo
// associa a un'applicazione. Solo chi configura DevSecOps.
func (s *Server) dsoUpdateService(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ServiceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.UpdateService(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoInstallations elenca le installazioni dei servizi attivi di un'applicazione, le dismesse in fondo.
func (s *Server) dsoInstallations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Installations(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// dsoJoinProduct riunisce altre applicazioni di terze parti in quella indicata; con dry_run mostra soltanto
// che cosa cambierebbe.
func (s *Server) dsoJoinProduct(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.JoinInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	// L'anteprima non cambia nulla: non è una modifica da annunciare alle pagine aperte.
	if in.DryRun {
		shared.Quiet(r)
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.JoinProduct(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// dsoNewInstallation registra a mano dove gira un servizio (201): è un deploy riuscito con fonte «manual».
func (s *Server) dsoNewInstallation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.NewInstallation
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.DeclareInstallation(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// dsoUpdateInstallation cambia i dettagli di un'installazione, la dismette («qui non gira più») o la riattiva.
func (s *Server) dsoUpdateInstallation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.InstallationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.UpdateInstallation(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoConfig legge la configurazione DevSecOps: impostazioni, ambienti, servizi e change; con summary=1 solo i
// conteggi, con section la cronologia di quella sezione, a pagine.
func (s *Server) dsoConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if section := r.URL.Query().Get("section"); section != "" {
			page := historyPage(r)
			if page == nil {
				page = &devsecops.HistoryPage{}
			}
			items, err := s.DevSecOps.ConfigHistory(r.Context(), tx, shared.ActorOf(r, p), section, page)
			return historyResult(items, page), err
		}
		return s.DevSecOps.Config(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("summary") == "1")
	})
}

// dsoSaveSettings salva le impostazioni DevSecOps; i nomi degli ambienti di produzione valgono per quelli
// creati da qui in poi.
func (s *Server) dsoSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.Settings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SaveSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// dsoUpdateEnvironment cambia ordine, tipo, produzione, esclusione e alias di un ambiente; risponde 204. Solo
// chi configura DevSecOps.
func (s *Server) dsoUpdateEnvironment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.EnvInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.DevSecOps.UpdateEnvironment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoUpdateChange modifica un change, indicato anche con il suo numero o un alias. Numero e titolo li cambia
// solo l'amministratore; la richiesta collegata anche chi lavora su di essa.
func (s *Server) dsoUpdateChange(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ChangeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.UpdateChange(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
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
		return s.DevSecOps.PushBranches(r.Context(), tx, shared.ActorOf(r, p), in.BranchSet)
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
		return s.DevSecOps.PushCodeScan(r.Context(), tx, shared.ActorOf(r, p), in.CodeScan)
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
		return s.DevSecOps.PushLifecycle(r.Context(), tx, shared.ActorOf(r, p), in.Lifecycle)
	})
}

// pipelineCheck verifica nome, repository, applicazione ed eventuale coppia ambiente e versione di un
// servizio, rifiutando i nomi già usati con un'altra associazione. Con il token della pipeline registra anche
// la ricevuta; da una sessione si limita a validare.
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
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		check, err := devsecops.CheckPipeline(r.Context(), tx, in.Service, in.Environment, in.Version, p.TokenID != "")
		if err != nil {
			return nil, err
		}
		if p.TokenID == "" {
			return validationOut{Validated: true}, nil
		}
		return check, nil
	})
}

// pipelineChecks elenca le ricevute delle verifiche di pipeline più recenti, per mostrare se la pipeline ha
// raggiunto Regia.
func (s *Server) pipelineChecks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := devsecops.RecentPipelineChecks(r.Context(), tx)
		return itemsOut{Items: items}, err
	})
}
