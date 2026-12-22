package grc

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"time"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/collab"
	"regia/internal/modules/grc"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// GrcInit riusa il servizio GRC o lo registra nel motore e collega l’archivio degli allegati solo se disponibile.
func (s *Server) GrcInit(o shared.Options) {
	s.GRC = o.GRC
	if s.GRC == nil && o.Engine != nil {
		s.GRC = grc.Register(o.Engine)
	}
	if o.FilesDir != "" {
		if fs, err := collab.NewFileStore(o.FilesDir); err == nil {
			s.GRCFiles = fs
		}
	}
}

func (s *Server) grcRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/grc/dashboard", shared.InTenant(s.grcDashboard))
	mux.HandleFunc("GET /api/v1/grc/library", shared.InTenant(s.grcLibrary))
	mux.HandleFunc("PUT /api/v1/grc/settings", shared.InTenant(s.grcSettings))
	mux.HandleFunc("GET /api/v1/grc/export", shared.InTenant(s.grcExportPackage))
	mux.HandleFunc("POST /api/v1/grc/import", shared.InTenant(s.grcImportPackage))
	mux.HandleFunc("GET /api/v1/grc/audit-pack", shared.InTenant(s.grcAuditPack))
	// Cataloghi.
	mux.HandleFunc("POST /api/v1/grc/starters/{key}", shared.InTenant(s.grcImportStarter))
	mux.HandleFunc("POST /api/v1/grc/frameworks/import", shared.InTenant(s.grcImportCatalog))
	mux.HandleFunc("GET /api/v1/grc/frameworks/{key}", shared.InTenant(s.grcFramework))
	mux.HandleFunc("GET /api/v1/grc/frameworks/{key}/coverage", shared.InTenant(s.grcCoverage))
	mux.HandleFunc("GET /api/v1/grc/frameworks/{key}/export", shared.InTenant(s.grcExportCatalog))
	mux.HandleFunc("POST /api/v1/grc/frameworks/{key}/draft", shared.InTenant(s.grcNewDraft))
	mux.HandleFunc("DELETE /api/v1/grc/frameworks/{key}/draft", shared.InTenant(s.grcDiscardDraft))
	mux.HandleFunc("PUT /api/v1/grc/frameworks/{key}/draft/items", shared.InTenant(s.grcDraftItem))
	mux.HandleFunc("DELETE /api/v1/grc/frameworks/{key}/draft/items", shared.InTenant(s.grcRemoveDraftItem))
	mux.HandleFunc("POST /api/v1/grc/frameworks/{key}/publish", shared.InTenant(s.grcPublish))
	mux.HandleFunc("PUT /api/v1/grc/frameworks/{key}/status", shared.InTenant(s.grcStatus))
	// Corrispondenze tra normative.
	mux.HandleFunc("GET /api/v1/grc/mappings", shared.InTenant(s.grcMappings))
	mux.HandleFunc("GET /api/v1/grc/mappings.csv", shared.InTenant(s.grcMappingsCSV))
	mux.HandleFunc("POST /api/v1/grc/mappings", shared.InTenant(s.grcAddMapping))
	mux.HandleFunc("POST /api/v1/grc/mappings/import", shared.InTenant(s.grcImportMappings))
	mux.HandleFunc("DELETE /api/v1/grc/mappings/{id}", shared.InTenant(s.grcDeleteMapping))
	// Requisiti normativi e applicabilità.
	mux.HandleFunc("GET /api/v1/grc/requirements/{id}", shared.InTenant(s.grcRequirement))
	mux.HandleFunc("PUT /api/v1/grc/requirements/{id}/applicability", shared.InTenant(s.grcRequirementApplicability))
	mux.HandleFunc("GET /api/v1/grc/rules", shared.InTenant(s.grcRules))
	mux.HandleFunc("PUT /api/v1/grc/rules", shared.InTenant(s.grcSaveRules))
	mux.HandleFunc("POST /api/v1/grc/rules/preview", shared.InTenant(s.grcPreview))
	mux.HandleFunc("POST /api/v1/grc/recompute", shared.InTenant(s.grcRecompute))
	mux.HandleFunc("GET /api/v1/grc/scopes/{kind}/{target}", shared.InTenant(s.grcScope))
	// Controlli.
	mux.HandleFunc("GET /api/v1/grc/controls", shared.InTenant(s.grcControls))
	mux.HandleFunc("POST /api/v1/grc/controls", shared.InTenant(s.grcCreateControl))
	mux.HandleFunc("GET /api/v1/grc/controls/{ref}", shared.InTenant(s.grcControl))
	mux.HandleFunc("PATCH /api/v1/grc/controls/{ref}", shared.InTenant(s.grcUpdateControl))
	mux.HandleFunc("POST /api/v1/grc/controls/{ref}/assessment", shared.InTenant(s.grcAssess))
	mux.HandleFunc("PUT /api/v1/grc/controls/{ref}/requirements", shared.InTenant(s.grcControlRequirements))
	mux.HandleFunc("PUT /api/v1/grc/controls/{ref}/scopes", shared.InTenant(s.grcControlScopes))
	// Evidenze.
	mux.HandleFunc("GET /api/v1/grc/evidence", shared.InTenant(s.grcEvidenceList))
	mux.HandleFunc("POST /api/v1/grc/evidence", shared.InTenant(s.grcCreateEvidence))
	mux.HandleFunc("POST /api/v1/grc/evidence/automatic", shared.InTenant(s.grcAutomatic))
	mux.HandleFunc("GET /api/v1/grc/evidence/{ref}", shared.InTenant(s.grcEvidence))
	mux.HandleFunc("POST /api/v1/grc/evidence/{ref}/validate", shared.InTenant(s.grcValidate))
	mux.HandleFunc("POST /api/v1/grc/evidence/{ref}/reject", shared.InTenant(s.grcEvidenceStatus("rejected")))
	mux.HandleFunc("POST /api/v1/grc/evidence/{ref}/revoke", shared.InTenant(s.grcEvidenceStatus("revoked")))
	// Requisiti di progetto → requisiti normativi.
	mux.HandleFunc("GET /api/v1/grc/project-requirements/{ref}/links", shared.InTenant(s.grcLinks))
	mux.HandleFunc("PUT /api/v1/grc/project-requirements/{ref}/links", shared.InTenant(s.grcSetLinks))
	s.grcLivingRoutes(mux)
	s.grcAuditRoutes(mux)
}

// grcDashboard restituisce il cruscotto della conformità.
func (s *Server) grcDashboard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.Dashboard, error) {
		return s.GRC.Dashboard(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// grcLibrary restituisce la libreria delle normative, con le versioni disponibili e quelle abilitate.
func (s *Server) grcLibrary(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.Library, error) {
		return s.GRC.Library(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// grcSettings aggiorna le impostazioni della conformità.
func (s *Server) grcSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.Settings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Settings, error) {
		return s.GRC.UpdateSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// Download scrive un file da scaricare con il nome indicato.
func Download(w http.ResponseWriter, contentType, name string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(body)
}

// grcAuditPack scarica un archivio zip per l'audit di conformità, anche di una sola normativa (parametro framework). L'esportazione resta nel registro.
func (s *Server) grcAuditPack(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	f, err := os.CreateTemp("", "regia-audit-*.zip")
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	framework := r.URL.Query().Get("framework")
	var files grc.FileSource
	if s.GRCFiles != nil {
		files = s.GRCFiles
	}
	// Non in sola lettura: l'export resta nell'audit.
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.GRC.WriteAuditPack(r.Context(), tx, shared.ActorOf(r, p), f, framework, files)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		s.Internal(w, r, err)
		return
	}
	name := "audit-conformita"
	if framework != "" {
		name += "-" + framework
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+"-"+time.Now().Format(time.DateOnly)+`.zip"`)
	_, _ = io.Copy(w, f)
}

// grcFramework restituisce una normativa con i suoi requisiti; con il parametro draft restituisce la bozza.
func (s *Server) grcFramework(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkDetail, error) {
		return s.GRC.Framework(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), r.URL.Query().Get("draft") != "")
	})
}

// grcCoverage restituisce la copertura dei requisiti di una normativa da parte dei controlli.
func (s *Server) grcCoverage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkCoverage, error) {
		return s.GRC.FrameworkCoverage(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// grcMappings elenca le corrispondenze tra requisiti di normative diverse, filtrabili per normativa, con i tipi di relazione ammessi.
func (s *Server) grcMappings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.Mappings(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("framework"))
		return mappingList{Items: items, Relations: grc.RelationNames}, err
	})
}

// grcMappingsCSV scarica in CSV le corrispondenze tra normative, anche di una sola normativa.
func (s *Server) grcMappingsCSV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var items []grc.MappingView
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		items, err = s.GRC.Mappings(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("framework"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	var b bytes.Buffer
	if err := grc.WriteMappingsCSV(&b, items); err != nil {
		s.Internal(w, r, err)
		return
	}
	Download(w, "text/csv; charset=utf-8", "corrispondenze-"+time.Now().Format(time.DateOnly)+".csv", b.Bytes())
}

// grcAddMapping aggiunge una corrispondenza tra due requisiti di normative diverse.
func (s *Server) grcAddMapping(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.MappingInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.MappingView, error) {
		return s.GRC.AddMapping(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// grcImportMappings importa corrispondenze tra normative da un CSV e restituisce quante ne ha create e quante righe conteneva.
func (s *Server) grcImportMappings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		CSV string `json:"csv"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ms, err := grc.MappingsFromCSV(in.CSV)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		res, err := s.GRC.ImportPackage(r.Context(), tx, shared.ActorOf(r, p), &grc.Package{Format: grc.PackageFormat, Mappings: ms}, false)
		if err != nil {
			return nil, err
		}
		return mappingImportResult{Created: res.Mappings, Rows: len(ms)}, nil
	})
}

// grcDeleteMapping elimina una corrispondenza tra normative.
func (s *Server) grcDeleteMapping(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.GRC.DeleteMapping(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// grcRequirement restituisce un requisito normativo con i controlli che lo coprono.
func (s *Server) grcRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.RequirementDetail, error) {
		return s.GRC.Requirement(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// grcRequirementApplicability propone le decisioni di applicabilità di un requisito; passano dal circuito di approvazione della configurazione.
func (s *Server) grcRequirementApplicability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []grc.Decision `json:"items"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VReqApplicability, r.PathValue("id"), in, http.StatusOK)
}

// grcRules elenca le regole che decidono l'applicabilità dei requisiti.
func (s *Server) grcRules(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.RulesView, error) {
		return s.GRC.Rules(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// grcSaveRules salva le regole di applicabilità e restituisce l'elenco aggiornato.
func (s *Server) grcSaveRules(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []grc.RuleInput `json:"items"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.RulesView, error) {
		return s.GRC.SaveRules(r.Context(), tx, shared.ActorOf(r, p), in.Items)
	})
}

// grcPreview mostra quali elementi rientrano in una condizione di applicabilità su un perimetro, senza salvarla.
func (s *Server) grcPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Scope     string `json:"scope"`
		Condition string `json:"condition"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.Preview(r.Context(), tx, shared.ActorOf(r, p), in.Scope, in.Condition)
		return listOf(items), err
	})
}

// grcRecompute ricalcola l'applicabilità dei requisiti con le regole in vigore. Serve il permesso di amministrazione della conformità.
func (s *Server) grcRecompute(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.RecomputeResult, error) {
		a := shared.ActorOf(r, p)
		if !a.Has(grc.PermAdmin) {
			return nil, engine.ErrForbidden
		}
		return s.GRC.Recompute(r.Context(), tx, a)
	})
}

// grcScope restituisce lo stato di conformità di un perimetro (tipo e destinazione nel percorso).
func (s *Server) grcScope(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.ScopeCompliance, error) {
		return s.GRC.ScopeCompliance(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("kind"), r.PathValue("target"))
	})
}

// grcControls elenca i controlli.
func (s *Server) grcControls(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.Controls(r.Context(), tx, shared.ActorOf(r, p))
		return listOf(items), err
	})
}

// grcCreateControl crea un controllo.
func (s *Server) grcCreateControl(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.ControlInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.ControlView, error) {
		return s.GRC.CreateControl(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// grcControl restituisce un controllo con i requisiti che copre.
func (s *Server) grcControl(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.ControlView, error) {
		return s.GRC.Control(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// grcUpdateControl modifica i dati di un controllo.
func (s *Server) grcUpdateControl(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.ControlUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.ControlView, error) {
		return s.GRC.UpdateControl(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// grcAssess registra la valutazione di efficacia di un controllo, con una nota.
func (s *Server) grcAssess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Effectiveness string `json:"effectiveness"`
		Note          string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.ControlView, error) {
		return s.GRC.Assess(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Effectiveness, in.Note)
	})
}

// grcControlRequirements sostituisce i requisiti normativi coperti da un controllo.
func (s *Server) grcControlRequirements(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []grc.MappedInput `json:"items"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.ControlView, error) {
		return s.GRC.SetControlRequirements(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Items)
	})
}

// grcControlScopes propone le decisioni di applicabilità di un controllo ai perimetri; passano dal circuito di approvazione della configurazione.
func (s *Server) grcControlScopes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []grc.Decision `json:"items"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VCtrlApplicability, r.PathValue("ref"), in, http.StatusOK)
}

// grcEvidenceList elenca le evidenze, filtrabili per stato.
func (s *Server) grcEvidenceList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.EvidenceList(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("status"))
		return listOf(items), err
	})
}

// grcCreateEvidence registra un'evidenza di un controllo.
func (s *Server) grcCreateEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.EvidenceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.EvidenceView, error) {
		return s.GRC.CreateEvidence(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// grcAutomatic registra un'evidenza automatica. Risponde 201 se ne crea una nuova, 200 se esisteva già.
func (s *Server) grcAutomatic(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.AutoEvidence
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *grc.AutoResult
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.GRC.RecordAutomatic(r.Context(), tx, shared.ActorOf(r, p), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	status := http.StatusOK
	if out.Created {
		status = http.StatusCreated
	}
	shared.WriteJSON(w, status, out)
}

// grcEvidence restituisce un'evidenza.
func (s *Server) grcEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.EvidenceView, error) {
		return s.GRC.Evidence(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// grcValidate convalida un'evidenza.
func (s *Server) grcValidate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.ValidateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.EvidenceView, error) {
		return s.GRC.Validate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// grcEvidenceStatus cambia lo stato di un'evidenza (rifiutata o revocata, secondo la rotta) con una nota facoltativa.
func (s *Server) grcEvidenceStatus(status string) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in struct {
			Note string `json:"note"`
		}
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.EvidenceView, error) {
			return s.GRC.SetEvidenceStatus(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), status, in.Note)
		})
	}
}

// grcLinks restituisce i requisiti normativi collegati a un requisito di progetto.
func (s *Server) grcLinks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.LinksView, error) {
		return s.GRC.RequirementLinks(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// grcSetLinks sostituisce i requisiti normativi collegati a un requisito di progetto.
func (s *Server) grcSetLinks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Refs []string `json:"refs"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.LinksView, error) {
		return s.GRC.SetRequirementLinks(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Refs)
	})
}
