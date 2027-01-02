package testmgmt

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	devsecopshttp "regia/internal/api/devsecops"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
)

// TestingInit collega la gestione dei test alle approvazioni e avvia la ripresa delle importazioni ALM quando abilitata.
func (s *Server) TestingInit(o shared.Options) {
	if o.Engine == nil {
		return
	}
	s.TestManagement = testmgmt.Register(o.Engine)
	s.TestManagement.SetApprovals(o.Approvals)
	// Migrazione da ALM con lo storico: usa il connettore in lettura, se c'è.
	if o.ALM != nil && o.DB != nil {
		s.TestManagement.UseALM(o.ALM, o.DB, o.Log)
		if !o.SkipImportRecovery {
			go s.TestManagement.ResumeImports(context.Background())
		}
	}
}

func (s *Server) testingRoutes(mux *http.ServeMux) {
	const base = "/api/v1/testing"
	mux.HandleFunc("POST "+base+"/setup", shared.InTenant(s.tmSetup))
	s.testingAIRoutes(mux)
	s.testingRegressionRoutes(mux)
	s.testingAcceptanceRoutes(mux)
	mux.HandleFunc("GET "+base+"/spaces", shared.InTenant(s.tmSpaces))
	mux.HandleFunc("GET "+base+"/plan", shared.InTenant(s.tmPlan))
	mux.HandleFunc("POST "+base+"/folders", shared.InTenant(s.tmCreateFolder))
	mux.HandleFunc("PUT "+base+"/folders/{id}", shared.InTenant(s.tmUpdateFolder))
	mux.HandleFunc("DELETE "+base+"/folders/{id}", shared.InTenant(s.tmDeleteFolder))
	mux.HandleFunc("POST "+base+"/cases", shared.InTenant(s.tmCreateCase))
	mux.HandleFunc("GET "+base+"/cases/{ref}", shared.InTenant(s.tmCase))
	mux.HandleFunc("PUT "+base+"/cases/{ref}", shared.InTenant(s.tmUpdateCase))
	mux.HandleFunc("GET "+base+"/cases/{ref}/versions", shared.InTenant(s.tmVersions))
	mux.HandleFunc("POST "+base+"/cases/{ref}/verifies", shared.InTenant(s.tmLink))
	mux.HandleFunc("DELETE "+base+"/cases/{ref}/verifies", shared.InTenant(s.tmUnlink))
	mux.HandleFunc("GET "+base+"/coverage/{ref}", shared.InTenant(s.tmCoverage))
	mux.HandleFunc("GET "+base+"/cases/{ref}/runs", shared.InTenant(s.tmCaseRuns))
	mux.HandleFunc("GET "+base+"/cycles", shared.InTenant(s.tmCycles))
	mux.HandleFunc("POST "+base+"/cycles", shared.InTenant(s.tmCreateCycle))
	mux.HandleFunc("GET "+base+"/cycles/{id}", shared.InTenant(s.tmCycle))
	mux.HandleFunc("PUT "+base+"/cycles/{id}", shared.InTenant(s.tmUpdateCycle))
	mux.HandleFunc("POST "+base+"/cycles/{id}/items", shared.InTenant(s.tmAddItems))
	mux.HandleFunc("PUT "+base+"/items/{id}", shared.InTenant(s.tmAssignItem))
	mux.HandleFunc("DELETE "+base+"/items/{id}", shared.InTenant(s.tmRemoveItem))
	mux.HandleFunc("POST "+base+"/items/{id}/runs", shared.InTenant(s.tmStartRun))
	mux.HandleFunc("GET "+base+"/mine", shared.InTenant(s.tmMine))
	mux.HandleFunc("GET "+base+"/runs/{id}", shared.InTenant(s.tmRun))
	mux.HandleFunc("PUT "+base+"/runs/{id}/steps/{n}", shared.InTenant(s.tmRecordStep))
	mux.HandleFunc("POST "+base+"/runs/{id}/steps/{n}/bug", shared.InTenant(s.tmBug))
	mux.HandleFunc("PUT "+base+"/runs/{id}/steps/{n}/bug", shared.InTenant(s.tmLinkBug))
	mux.HandleFunc("DELETE "+base+"/runs/{id}/steps/{n}/bug", shared.InTenant(s.tmUnlinkBug))
	mux.HandleFunc("POST "+base+"/runs/{id}/finish", shared.InTenant(s.tmFinish))
	mux.HandleFunc("DELETE "+base+"/runs/{id}", shared.InTenant(s.tmAbort))
	mux.HandleFunc("GET "+base+"/settings", shared.InTenant(s.tmSettings))
	mux.HandleFunc("PUT "+base+"/settings", shared.InTenant(s.tmSaveSettings))
	mux.HandleFunc("PUT "+base+"/settings/applications/{ref}", shared.InTenant(s.tmAppSource))
	mux.HandleFunc("POST "+base+"/junit", shared.InTenant(s.tmJUnit))
	mux.HandleFunc("GET "+base+"/alm-imports", shared.InTenant(s.tmImports))
	mux.HandleFunc("GET "+base+"/alm-imports/sources", shared.InTenant(s.tmImportSources))
	mux.HandleFunc("POST "+base+"/alm-imports/preview", shared.InTenant(s.tmImportPreview))
	mux.HandleFunc("POST "+base+"/alm-imports", shared.InTenant(s.tmStartImport))
	mux.HandleFunc("GET "+base+"/alm-imports/{id}", shared.InTenant(s.tmImport))
	mux.HandleFunc("POST "+base+"/alm-imports/{id}/{action}", shared.InTenant(s.tmImportAction))
}

// tmSetup prepara la gestione dei test nell'organizzazione e ne restituisce l'esito.
// Serve il permesso di amministrare i test o essere amministratore dell'organizzazione.
func (s *Server) tmSetup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.SetupResult, error) {
		return s.TestManagement.Setup(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

// tmSpaces elenca gli spazi in cui si possono scrivere casi di test e che la persona può leggere.
func (s *Server) tmSpaces(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.TestManagement.Spaces(r.Context(), tx, shared.ActorOf(r, p))
		return itemsDTO[testmgmt.SpaceInfo]{Items: items}, err
	})
}

// tmPlan restituisce il piano dei test di uno spazio: cartelle e casi.
// Si filtra per spazio, cartella (con `deep=true` anche le sottocartelle), testo, tipo e stato; `limit` e `offset` paginano i casi.
func (s *Server) tmPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	f := testmgmt.PlanFilter{Space: q.Get("space"), Folder: q.Get("folder"), Deep: q.Get("deep") == "true", Q: q.Get("q"),
		Kind: q.Get("kind"), State: q.Get("state"), Limit: limit, Offset: offset}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Plan, error) {
		return s.TestManagement.Plan(r.Context(), tx, shared.ActorOf(r, p), f)
	})
}

// tmCreateFolder crea una cartella nel piano dei test.
func (s *Server) tmCreateFolder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.FolderInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.Folder, error) {
		return s.TestManagement.CreateFolder(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// tmUpdateFolder modifica una cartella del piano dei test.
func (s *Server) tmUpdateFolder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.FolderInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Folder, error) {
		return s.TestManagement.UpdateFolder(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// tmDeleteFolder elimina una cartella del piano dei test.
func (s *Server) tmDeleteFolder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.TestManagement.DeleteFolder(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// tmCreateCase crea un caso di test.
func (s *Server) tmCreateCase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.CaseView, error) {
		return s.TestManagement.CreateCase(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// tmCase restituisce un caso di test con i passi, la copertura (che cosa verifica) e l'origine.
// Risponde 404 se il caso non esiste o non è visibile.
func (s *Server) tmCase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Non in sola lettura: un caso nato da «Nuovo elemento» riceve qui la sua estensione vuota.
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CaseView, error) {
		return s.TestManagement.Case(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// tmUpdateCase modifica un caso di test.
func (s *Server) tmUpdateCase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CaseUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CaseView, error) {
		return s.TestManagement.UpdateCase(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// tmVersions elenca le versioni di un caso di test.
func (s *Server) tmVersions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.TestManagement.Versions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemsDTO[testmgmt.CaseVersion]{Items: items}, err
	})
}

// tmLink collega un caso di test a un elemento che verifica (relazione «verifica»).
func (s *Server) tmLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Target string `json:"target"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.Cover, error) {
		return s.TestManagement.Link(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Target)
	})
}

// tmUnlink toglie il collegamento tra un caso di test e l'elemento indicato in `target`.
func (s *Server) tmUnlink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.TestManagement.Unlink(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("target"))
	})
}

// tmCoverage restituisce la copertura dei test di un elemento.
func (s *Server) tmCoverage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Coverage, error) {
		return s.TestManagement.CoverageOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// tmCaseRuns elenca le esecuzioni di un caso di test, a pagine (limit, offset).
func (s *Server) tmCaseRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		limit, offset := shared.PageParams(r)
		return s.TestManagement.CaseRuns(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), limit, offset)
	})
}

// tmCycles elenca i cicli di test, filtrabili per applicazione, stato, tipo, progetto, testo e solo i propri (`mine=true`).
func (s *Server) tmCycles(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := testmgmt.CycleFilter{Application: q.Get("application"), Status: q.Get("status"), Mine: q.Get("mine") == "true", Q: q.Get("q"), Kind: q.Get("kind"), Project: q.Get("project")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.TestManagement.Cycles(r.Context(), tx, shared.ActorOf(r, p), f)
		return itemsDTO[testmgmt.CycleBrief]{Items: items}, err
	})
}

// tmCreateCycle crea un ciclo di test.
func (s *Server) tmCreateCycle(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CycleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.CycleView, error) {
		return s.TestManagement.CreateCycle(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// tmCycle restituisce un ciclo di test.
func (s *Server) tmCycle(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CycleView, error) {
		return s.TestManagement.Cycle(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// tmUpdateCycle modifica un ciclo di test.
func (s *Server) tmUpdateCycle(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CycleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CycleView, error) {
		return s.TestManagement.UpdateCycle(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// tmAddItems pianifica casi di test in un ciclo; quelli già presenti vengono saltati.
func (s *Server) tmAddItems(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.PlanInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.AddItemsResult, error) {
		return s.TestManagement.AddItems(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// tmAssignItem cambia chi esegue un caso pianificato; `assignee` vuoto lo lascia senza esecutore.
func (s *Server) tmAssignItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Assignee string `json:"assignee"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.TestManagement.AssignItem(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Assignee)
	})
}

// tmRemoveItem toglie un caso pianificato da un ciclo.
func (s *Server) tmRemoveItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.TestManagement.RemoveItem(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// tmStartRun avvia, o riprende, l'esecuzione di un caso pianificato.
// Serve il permesso di eseguire i test.
func (s *Server) tmStartRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.TestManagement.StartRun(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// tmMine elenca i casi da eseguire assegnati alla persona nei cicli aperti.
func (s *Server) tmMine(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.TestManagement.Mine(r.Context(), tx, shared.ActorOf(r, p))
		return itemsDTO[testmgmt.MyItem]{Items: items}, err
	})
}

// tmRun restituisce un'esecuzione di test.
func (s *Server) tmRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.TestManagement.Run(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func stepNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		shared.ValidationProblem(w, r, "n", "numero del passo non valido")
		return 0, false
	}
	return n, true
}

// tmRecordStep registra l'esito e il risultato effettivo di un passo dell'esecuzione.
func (s *Server) tmRecordStep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, ok := stepNumber(w, r)
	if !ok {
		return
	}
	var in testmgmt.StepInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.TestManagement.RecordStep(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), n, in)
	})
}

// tmBug apre un bug precompilato a partire da un passo dell'esecuzione.
// Il bug verifica il caso ed è un difetto del ciclo.
func (s *Server) tmBug(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, ok := stepNumber(w, r)
	if !ok {
		return
	}
	var in testmgmt.BugInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.TestManagement.BugFromStep(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), n, in)
	})
}

// tmLinkBug collega al passo un bug che c'è già.
func (s *Server) tmLinkBug(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, ok := stepNumber(w, r)
	if !ok {
		return
	}
	var in struct {
		Bug string `json:"bug"` // chiave o id
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.TestManagement.LinkBug(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), n, in.Bug)
	})
}

// tmUnlinkBug stacca dal passo il bug collegato.
func (s *Server) tmUnlinkBug(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, ok := stepNumber(w, r)
	if !ok {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.TestManagement.UnlinkBug(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), n)
	})
}

// tmFinish conclude l'esecuzione e riporta l'esito sul caso pianificato.
// Il corpo è facoltativo.
func (s *Server) tmFinish(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.FinishInput
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.TestManagement.FinishRun(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// tmAbort annulla un'esecuzione in corso e lascia il caso come era.
func (s *Server) tmAbort(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.TestManagement.AbortRun(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// tmSettings restituisce le impostazioni della gestione dei test.
func (s *Server) tmSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Settings, error) {
		return s.TestManagement.GetSettings(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// tmSaveSettings salva le impostazioni della gestione dei test.
func (s *Server) tmSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.SettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Settings, error) {
		return s.TestManagement.SaveSettings(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// tmAppSource sceglie lo strumento dei test di un'applicazione (`source` vuoto = come l'organizzazione).
// Serve il permesso di amministrare i test.
func (s *Server) tmAppSource(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Source string `json:"source"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Settings, error) {
		return s.TestManagement.SetAppSource(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Source)
	})
}

// tmJUnit riceve un file JUnit XML dalla pipeline (Content-Type application/xml o text/xml,
// anche con Content-Encoding: gzip), fino a 32 MB.
func (s *Server) tmJUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !testmgmt.CanPushJUnit(shared.ActorOf(r, p)) {
		shared.WriteProblem(w, r, http.StatusForbidden, "auth.forbidden", "serve il permesso devsecops.write o testing.execute")
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "xml") {
		shared.WriteProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: application/xml")
		return
	}
	var body io.Reader = http.MaxBytesReader(w, r.Body, devsecopshttp.MaxPushBody)
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Content-Encoding")), "gzip") {
		gz, err := gzip.NewReader(body)
		if err != nil {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_gzip", "corpo gzip non valido")
			return
		}
		defer gz.Close()
		body = io.LimitReader(gz, 2*devsecopshttp.MaxPushBody+1)
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", fmt.Sprintf("invio troppo grande (massimo %d MB)", devsecopshttp.MaxPushBody>>20))
		} else {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_body", "corpo della richiesta illeggibile")
		}
		return
	}
	if len(raw) > 2*devsecopshttp.MaxPushBody {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", fmt.Sprintf("invio troppo grande (massimo %d MB decompressi)", (2*devsecopshttp.MaxPushBody)>>20))
		return
	}
	q := r.URL.Query()
	in := testmgmt.JUnitInput{Application: q.Get("application"), Version: q.Get("version"), Environment: q.Get("environment"),
		Change: q.Get("change"), Cycle: q.Get("cycle"), Space: q.Get("space")}
	var rep *testmgmt.JUnitReport
	shared.TenantJSON(s.State, w, r, p, false, http.StatusAccepted, func(tx pgx.Tx) (*testmgmt.JUnitReport, error) {
		var err error
		rep, err = s.TestManagement.ImportJUnit(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in, raw)
		return rep, err
	})
}

// tmImports elenca le migrazioni di test da ALM.
func (s *Server) tmImports(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.TestManagement.Imports(r.Context(), tx, shared.ActorOf(r, p))
		return itemsDTO[testmgmt.ImportView]{Items: items}, err
	})
}

// tmImportSources elenca le integrazioni ALM disponibili e i loro progetti.
func (s *Server) tmImportSources(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.TestManagement.ImportSources(r.Context(), tx, shared.ActorOf(r, p))
		return itemsDTO[testmgmt.ImportSource]{Items: items}, err
	})
}

// tmImportPreview conta che cosa c'è nel progetto ALM e propone l'abbinamento delle persone, senza importare nulla.
func (s *Server) tmImportPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.ImportInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	// L'anteprima parla con ALM: niente transazione aperta durante le chiamate.
	pv, err := s.TestManagement.PreviewImport(r.Context(), p.TenantID, shared.ActorOf(r, p), in)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, pv)
}

// tmStartImport registra una migrazione di test da ALM e la avvia in background.
// Risponde 202: l'avanzamento si legge dalla migrazione.
func (s *Server) tmStartImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.ImportInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusAccepted, func(tx pgx.Tx) (*testmgmt.ImportView, error) {
		return s.TestManagement.StartImport(shared.LangCtx(r.Context(), tx, p), tx, p.TenantID, shared.ActorOf(r, p), in)
	})
}

// tmImport restituisce lo stato di una migrazione di test da ALM.
func (s *Server) tmImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.ImportView, error) {
		return s.TestManagement.Import(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// tmImportAction esegue un'azione su una migrazione da ALM: `cancel` la ferma, `retry` la rimette in coda, `rollback` toglie ciò che aveva scritto.
// Un'azione diversa dà 404.
func (s *Server) tmImportAction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.ImportView, error) {
		ctx := shared.LangCtx(r.Context(), tx, p)
		switch r.PathValue("action") {
		case "cancel":
			return s.TestManagement.CancelImport(ctx, tx, shared.ActorOf(r, p), id)
		case "retry":
			return s.TestManagement.RetryImport(ctx, tx, p.TenantID, shared.ActorOf(r, p), id)
		case "rollback":
			return s.TestManagement.RollbackImport(ctx, tx, shared.ActorOf(r, p), id)
		}
		return nil, engine.NotFound("action", "", "azione inesistente")
	})
}
