package api

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
)

// Gestione dei test (docs/development/test-management.md): piano dei test con casi, passi,
// cartelle e copertura. Modulo «testing».
//
//	POST   /api/v1/testing/setup                     prepara il modulo in un tenant esistente
//	GET    /api/v1/testing/spaces                    spazi con il piano dei test
//	GET    /api/v1/testing/plan?space=&folder=&deep=&q=&kind=&state=&limit=&offset=
//	POST   /api/v1/testing/folders                   nuova cartella
//	PUT    /api/v1/testing/folders/{id}              rinomina o sposta
//	DELETE /api/v1/testing/folders/{id}              cancella una cartella vuota
//	POST   /api/v1/testing/cases                     nuovo caso di test
//	GET    /api/v1/testing/cases/{ref}               dettaglio con i passi
//	PUT    /api/v1/testing/cases/{ref}               passi, precondizioni, cartella, tipo, applicazione
//	GET    /api/v1/testing/cases/{ref}/versions      versioni dei passi
//	POST   /api/v1/testing/cases/{ref}/verifies      collega un elemento verificato {"target"}
//	DELETE /api/v1/testing/cases/{ref}/verifies?target=
//	GET    /api/v1/testing/coverage/{ref}            casi che verificano un elemento
//	GET    /api/v1/testing/cases/{ref}/runs          storia delle esecuzioni del caso
//	GET    /api/v1/testing/cycles?application=&status=&mine=&q=
//	POST   /api/v1/testing/cycles                    nuovo ciclo
//	GET    /api/v1/testing/cycles/{id}               ciclo con i casi pianificati e i difetti
//	PUT    /api/v1/testing/cycles/{id}               modifica, apre o chiude
//	POST   /api/v1/testing/cycles/{id}/items         pianifica casi {"cases"|"folder","deep","assignee"}
//	PUT    /api/v1/testing/items/{id}                assegnatario {"assignee"}
//	DELETE /api/v1/testing/items/{id}                toglie un caso senza esecuzioni
//	POST   /api/v1/testing/items/{id}/runs           avvia o riprende l'esecuzione
//	GET    /api/v1/testing/mine                      casi da eseguire assegnati a me
//	GET    /api/v1/testing/runs/{id}                 esecuzione con i passi
//	PUT    /api/v1/testing/runs/{id}/steps/{n}       esito e risultato effettivo del passo
//	POST   /api/v1/testing/runs/{id}/steps/{n}/bug   bug precompilato dal passo (anche a esecuzione conclusa)
//	PUT    /api/v1/testing/runs/{id}/steps/{n}/bug   collega un bug che c'è già {"bug"}
//	DELETE /api/v1/testing/runs/{id}/steps/{n}/bug   stacca il bug dal passo
//	POST   /api/v1/testing/runs/{id}/finish          conclude l'esecuzione
//	DELETE /api/v1/testing/runs/{id}                 annulla un'esecuzione in corso
//	GET    /api/v1/testing/settings                  strumento dei test (ALM, Regia, entrambi) ed eccezioni
//	PUT    /api/v1/testing/settings                  {"source","junit_space"}
//	PUT    /api/v1/testing/settings/applications/{ref} {"source"} ("" = come l'organizzazione)
//	GET    /api/v1/testing/alm-imports               migrazioni da ALM
//	GET    /api/v1/testing/alm-imports/sources       integrazioni ALM e progetti da migrare
//	POST   /api/v1/testing/alm-imports/preview       anteprima: quante entità, chi ha eseguito i test
//	POST   /api/v1/testing/alm-imports               avvia una migrazione in background
//	GET    /api/v1/testing/alm-imports/{id}          stato e numeri
//	POST   /api/v1/testing/alm-imports/{id}/cancel|retry|rollback
//	POST   /api/v1/testing/junit?application=&version=&environment=&change=&cycle=&space=
//	                                                 risultati JUnit XML dalla pipeline (anche gzip)

func (s *Server) testingInit(o Options) {
	if o.Engine == nil {
		return
	}
	s.tm = testmgmt.Register(o.Engine)
	s.tm.SetApprovals(o.Approvals)
	// Migrazione da ALM con lo storico: usa il connettore in lettura, se c'è.
	if o.ALM != nil && o.DB != nil {
		s.tm.UseALM(o.ALM, o.DB, o.Log)
		if !o.SkipImportRecovery {
			go s.tm.ResumeImports(context.Background())
		}
	}
}

func (s *Server) testingRoutes(mux *http.ServeMux) {
	const base = "/api/v1/testing"
	mux.HandleFunc("POST "+base+"/setup", inTenant(s.tmSetup))
	s.testingAIRoutes(mux)
	s.testingRegressionRoutes(mux)
	s.testingAcceptanceRoutes(mux)
	mux.HandleFunc("GET "+base+"/spaces", inTenant(s.tmSpaces))
	mux.HandleFunc("GET "+base+"/plan", inTenant(s.tmPlan))
	mux.HandleFunc("POST "+base+"/folders", inTenant(s.tmCreateFolder))
	mux.HandleFunc("PUT "+base+"/folders/{id}", inTenant(s.tmUpdateFolder))
	mux.HandleFunc("DELETE "+base+"/folders/{id}", inTenant(s.tmDeleteFolder))
	mux.HandleFunc("POST "+base+"/cases", inTenant(s.tmCreateCase))
	mux.HandleFunc("GET "+base+"/cases/{ref}", inTenant(s.tmCase))
	mux.HandleFunc("PUT "+base+"/cases/{ref}", inTenant(s.tmUpdateCase))
	mux.HandleFunc("GET "+base+"/cases/{ref}/versions", inTenant(s.tmVersions))
	mux.HandleFunc("POST "+base+"/cases/{ref}/verifies", inTenant(s.tmLink))
	mux.HandleFunc("DELETE "+base+"/cases/{ref}/verifies", inTenant(s.tmUnlink))
	mux.HandleFunc("GET "+base+"/coverage/{ref}", inTenant(s.tmCoverage))
	mux.HandleFunc("GET "+base+"/cases/{ref}/runs", inTenant(s.tmCaseRuns))
	mux.HandleFunc("GET "+base+"/cycles", inTenant(s.tmCycles))
	mux.HandleFunc("POST "+base+"/cycles", inTenant(s.tmCreateCycle))
	mux.HandleFunc("GET "+base+"/cycles/{id}", inTenant(s.tmCycle))
	mux.HandleFunc("PUT "+base+"/cycles/{id}", inTenant(s.tmUpdateCycle))
	mux.HandleFunc("POST "+base+"/cycles/{id}/items", inTenant(s.tmAddItems))
	mux.HandleFunc("PUT "+base+"/items/{id}", inTenant(s.tmAssignItem))
	mux.HandleFunc("DELETE "+base+"/items/{id}", inTenant(s.tmRemoveItem))
	mux.HandleFunc("POST "+base+"/items/{id}/runs", inTenant(s.tmStartRun))
	mux.HandleFunc("GET "+base+"/mine", inTenant(s.tmMine))
	mux.HandleFunc("GET "+base+"/runs/{id}", inTenant(s.tmRun))
	mux.HandleFunc("PUT "+base+"/runs/{id}/steps/{n}", inTenant(s.tmRecordStep))
	mux.HandleFunc("POST "+base+"/runs/{id}/steps/{n}/bug", inTenant(s.tmBug))
	mux.HandleFunc("PUT "+base+"/runs/{id}/steps/{n}/bug", inTenant(s.tmLinkBug))
	mux.HandleFunc("DELETE "+base+"/runs/{id}/steps/{n}/bug", inTenant(s.tmUnlinkBug))
	mux.HandleFunc("POST "+base+"/runs/{id}/finish", inTenant(s.tmFinish))
	mux.HandleFunc("DELETE "+base+"/runs/{id}", inTenant(s.tmAbort))
	mux.HandleFunc("GET "+base+"/settings", inTenant(s.tmSettings))
	mux.HandleFunc("PUT "+base+"/settings", inTenant(s.tmSaveSettings))
	mux.HandleFunc("PUT "+base+"/settings/applications/{ref}", inTenant(s.tmAppSource))
	mux.HandleFunc("POST "+base+"/junit", inTenant(s.tmJUnit))
	mux.HandleFunc("GET "+base+"/alm-imports", inTenant(s.tmImports))
	mux.HandleFunc("GET "+base+"/alm-imports/sources", inTenant(s.tmImportSources))
	mux.HandleFunc("POST "+base+"/alm-imports/preview", inTenant(s.tmImportPreview))
	mux.HandleFunc("POST "+base+"/alm-imports", inTenant(s.tmStartImport))
	mux.HandleFunc("GET "+base+"/alm-imports/{id}", inTenant(s.tmImport))
	mux.HandleFunc("POST "+base+"/alm-imports/{id}/{action}", inTenant(s.tmImportAction))
}

func (s *Server) tmSetup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]bool, error) {
		return s.tm.Setup(langCtx(r.Context(), tx, p), tx, actorOf(r, p))
	})
}

func (s *Server) tmSpaces(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.tm.Spaces(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) tmPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	f := testmgmt.PlanFilter{Space: q.Get("space"), Folder: q.Get("folder"), Deep: q.Get("deep") == "true", Q: q.Get("q"),
		Kind: q.Get("kind"), State: q.Get("state"), Limit: limit, Offset: offset}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Plan, error) {
		return s.tm.Plan(r.Context(), tx, actorOf(r, p), f)
	})
}

func (s *Server) tmCreateFolder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.FolderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.Folder, error) {
		return s.tm.CreateFolder(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) tmUpdateFolder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.FolderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Folder, error) {
		return s.tm.UpdateFolder(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) tmDeleteFolder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.tm.DeleteFolder(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) tmCreateCase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CaseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.CaseView, error) {
		return s.tm.CreateCase(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) tmCase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Non in sola lettura: un caso nato da «Nuovo elemento» riceve qui la sua estensione vuota.
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CaseView, error) {
		return s.tm.Case(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) tmUpdateCase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CaseUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CaseView, error) {
		return s.tm.UpdateCase(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) tmVersions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.tm.Versions(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) tmLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Target string `json:"target"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.Cover, error) {
		return s.tm.Link(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in.Target)
	})
}

func (s *Server) tmUnlink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.tm.Unlink(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("target"))
	})
}

func (s *Server) tmCoverage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Coverage, error) {
		return s.tm.CoverageOf(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) tmCaseRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.tm.CaseRuns(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) tmCycles(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := testmgmt.CycleFilter{Application: q.Get("application"), Status: q.Get("status"), Mine: q.Get("mine") == "true", Q: q.Get("q"), Kind: q.Get("kind"), Project: q.Get("project")}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.tm.Cycles(r.Context(), tx, actorOf(r, p), f)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) tmCreateCycle(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CycleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.CycleView, error) {
		return s.tm.CreateCycle(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) tmCycle(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CycleView, error) {
		return s.tm.Cycle(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) tmUpdateCycle(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CycleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CycleView, error) {
		return s.tm.UpdateCycle(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) tmAddItems(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.PlanInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]int, error) {
		return s.tm.AddItems(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) tmAssignItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Assignee string `json:"assignee"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.tm.AssignItem(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), in.Assignee)
	})
}

func (s *Server) tmRemoveItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.tm.RemoveItem(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) tmStartRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.tm.StartRun(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) tmMine(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.tm.Mine(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) tmRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.tm.Run(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func stepNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		validationProblem(w, r, "n", "numero del passo non valido")
		return 0, false
	}
	return n, true
}

func (s *Server) tmRecordStep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, ok := stepNumber(w, r)
	if !ok {
		return
	}
	var in testmgmt.StepInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.tm.RecordStep(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), n, in)
	})
}

func (s *Server) tmBug(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, ok := stepNumber(w, r)
	if !ok {
		return
	}
	var in testmgmt.BugInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.tm.BugFromStep(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), n, in)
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
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.tm.LinkBug(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), n, in.Bug)
	})
}

// tmUnlinkBug stacca dal passo il bug collegato.
func (s *Server) tmUnlinkBug(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, ok := stepNumber(w, r)
	if !ok {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.tm.UnlinkBug(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), n)
	})
}

func (s *Server) tmFinish(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.FinishInput
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.RunView, error) {
		return s.tm.FinishRun(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) tmAbort(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.tm.AbortRun(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) tmSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Settings, error) {
		return s.tm.GetSettings(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) tmSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.SettingsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Settings, error) {
		return s.tm.SaveSettings(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) tmAppSource(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Source string `json:"source"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Settings, error) {
		return s.tm.SetAppSource(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in.Source)
	})
}

// tmJUnit riceve un file JUnit XML dalla pipeline (Content-Type application/xml o text/xml,
// anche con Content-Encoding: gzip), fino a 32 MB.
func (s *Server) tmJUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !testmgmt.CanPushJUnit(actorOf(r, p)) {
		writeProblem(w, r, http.StatusForbidden, "auth.forbidden", "serve il permesso devsecops.write o testing.execute")
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "xml") {
		writeProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: application/xml")
		return
	}
	var body io.Reader = http.MaxBytesReader(w, r.Body, maxPushBody)
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Content-Encoding")), "gzip") {
		gz, err := gzip.NewReader(body)
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, "request.invalid_gzip", "corpo gzip non valido")
			return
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
		return
	}
	if len(raw) > 2*maxPushBody {
		writeProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", fmt.Sprintf("invio troppo grande (massimo %d MB decompressi)", (2*maxPushBody)>>20))
		return
	}
	q := r.URL.Query()
	in := testmgmt.JUnitInput{Application: q.Get("application"), Version: q.Get("version"), Environment: q.Get("environment"),
		Change: q.Get("change"), Cycle: q.Get("cycle"), Space: q.Get("space")}
	var rep *testmgmt.JUnitReport
	tenantJSON(s, w, r, p, false, http.StatusAccepted, func(tx pgx.Tx) (*testmgmt.JUnitReport, error) {
		var err error
		rep, err = s.tm.ImportJUnit(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in, raw)
		return rep, err
	})
}

func (s *Server) tmImports(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.tm.Imports(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) tmImportSources(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.tm.ImportSources(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) tmImportPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.ImportInput
	if !decodeJSON(w, r, &in) {
		return
	}
	// L'anteprima parla con ALM: niente transazione aperta durante le chiamate.
	pv, err := s.tm.PreviewImport(r.Context(), p.TenantID, actorOf(r, p), in)
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pv)
}

func (s *Server) tmStartImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.ImportInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusAccepted, func(tx pgx.Tx) (*testmgmt.ImportView, error) {
		return s.tm.StartImport(langCtx(r.Context(), tx, p), tx, p.TenantID, actorOf(r, p), in)
	})
}

func (s *Server) tmImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.ImportView, error) {
		return s.tm.Import(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) tmImportAction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.ImportView, error) {
		ctx := langCtx(r.Context(), tx, p)
		switch r.PathValue("action") {
		case "cancel":
			return s.tm.CancelImport(ctx, tx, actorOf(r, p), id)
		case "retry":
			return s.tm.RetryImport(ctx, tx, p.TenantID, actorOf(r, p), id)
		case "rollback":
			return s.tm.RollbackImport(ctx, tx, actorOf(r, p), id)
		}
		return nil, engine.NotFound("action", "", "azione inesistente")
	})
}
