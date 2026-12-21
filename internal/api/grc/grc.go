package grc

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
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

func (s *Server) grcDashboard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.Dashboard, error) {
		return s.GRC.Dashboard(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) grcLibrary(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.Library, error) {
		return s.GRC.Library(r.Context(), tx, shared.ActorOf(r, p))
	})
}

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

func (s *Server) grcExportPackage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *grc.Package
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.GRC.ExportPackage(r.Context(), tx, shared.ActorOf(r, p))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	body, _ := json.MarshalIndent(out, "", "  ")
	Download(w, "application/json", "conformita-"+time.Now().Format(time.DateOnly)+".json", body)
}

func (s *Server) grcImportPackage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "pacchetto troppo grande (massimo 8 MB)")
		return
	}
	pkg, err := grc.ParsePackage(raw)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	publish := r.URL.Query().Get("publish") != "false"
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.ImportResult, error) {
		return s.GRC.ImportPackage(r.Context(), tx, shared.ActorOf(r, p), pkg, publish)
	})
}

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

func (s *Server) grcImportStarter(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	in := struct {
		Enable *bool `json:"enable"`
	}{}
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	enable := in.Enable == nil || *in.Enable
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.StarterResult, error) {
		return s.GRC.ImportStarter(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), enable)
	})
}

type grcImportInput struct {
	Format    string            `json:"format"` // json | csv | oscal
	Content   string            `json:"content"`
	Framework grc.FrameworkMeta `json:"framework"`
	Version   grc.VersionMeta   `json:"version"`
	Publish   bool              `json:"publish"`
	Enable    bool              `json:"enable"`
}

func (s *Server) grcImportCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grcImportInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var c *grc.CatalogFile
	var err error
	switch in.Format {
	case "json", "":
		c, err = grc.DecodeCatalog([]byte(in.Content))
	case "csv":
		c, err = grc.CatalogFromCSV(in.Content, in.Framework, in.Version)
	case "oscal":
		c, err = grc.FromOSCAL([]byte(in.Content), in.Framework, in.Version.Version)
	default:
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "formato non ammesso (json, csv, oscal)")
		return
	}
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkInfo, error) {
		return s.GRC.ImportCatalog(r.Context(), tx, shared.ActorOf(r, p), c, grc.ImportOptions{Publish: in.Publish, Enable: in.Enable})
	})
}

func (s *Server) grcFramework(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkDetail, error) {
		return s.GRC.Framework(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), r.URL.Query().Get("draft") != "")
	})
}

func (s *Server) grcCoverage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkCoverage, error) {
		return s.GRC.FrameworkCoverage(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

func (s *Server) grcExportCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	format := r.URL.Query().Get("format")
	var c *grc.CatalogFile
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		c, err = s.GRC.Export(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), r.URL.Query().Get("version"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	base := c.Framework.Key + "-" + strings.NewReplacer("/", "-", " ", "-").Replace(c.Version.Version)
	switch format {
	case "oscal":
		body, err := grc.ToOSCAL(c, time.Now())
		if err != nil {
			s.Internal(w, r, err)
			return
		}
		Download(w, "application/json", base+".oscal.json", body)
	case "csv":
		var b bytes.Buffer
		if err := grc.WriteCatalogCSV(&b, c); err != nil {
			s.Internal(w, r, err)
			return
		}
		Download(w, "text/csv; charset=utf-8", base+".csv", b.Bytes())
	case "json", "":
		body, _ := json.MarshalIndent(c, "", "  ")
		Download(w, "application/json", base+".json", body)
	default:
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "formato non ammesso (json, csv, oscal)")
	}
}

func (s *Server) grcNewDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Version string `json:"version"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.FrameworkInfo, error) {
		return s.GRC.NewDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Version)
	})
}

func (s *Server) grcDiscardDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.GRC.DiscardDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

func (s *Server) grcDraftItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.CatalogItem
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkDetail, error) {
		return s.GRC.DraftItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in, false)
	})
}

func (s *Server) grcRemoveDraftItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkDetail, error) {
		return s.GRC.DraftItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), grc.CatalogItem{Ref: r.URL.Query().Get("ref")}, true)
	})
}

func (s *Server) grcPublish(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkInfo, error) {
		return s.GRC.Publish(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

func (s *Server) grcStatus(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Status string `json:"status"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkInfo, error) {
		return s.GRC.SetStatus(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Status)
	})
}

func (s *Server) grcMappings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.Mappings(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("framework"))
		return map[string]any{"items": items, "relations": grc.RelationNames}, err
	})
}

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

func (s *Server) grcAddMapping(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.MappingInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.MappingView, error) {
		return s.GRC.AddMapping(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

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
		return map[string]any{"created": res.Mappings, "rows": len(ms)}, nil
	})
}

func (s *Server) grcDeleteMapping(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.GRC.DeleteMapping(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) grcRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.RequirementDetail, error) {
		return s.GRC.Requirement(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) grcRequirementApplicability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []grc.Decision `json:"items"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VReqApplicability, r.PathValue("id"), in, http.StatusOK)
}

func (s *Server) grcRules(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.RulesView, error) {
		return s.GRC.Rules(r.Context(), tx, shared.ActorOf(r, p))
	})
}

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
		return map[string]any{"items": items}, err
	})
}

func (s *Server) grcRecompute(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.RecomputeResult, error) {
		a := shared.ActorOf(r, p)
		if !a.Has(grc.PermAdmin) {
			return nil, engine.ErrForbidden
		}
		return s.GRC.Recompute(r.Context(), tx, a)
	})
}

func (s *Server) grcScope(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.ScopeCompliance, error) {
		return s.GRC.ScopeCompliance(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("kind"), r.PathValue("target"))
	})
}

func (s *Server) grcControls(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.Controls(r.Context(), tx, shared.ActorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) grcCreateControl(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.ControlInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.ControlView, error) {
		return s.GRC.CreateControl(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) grcControl(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.ControlView, error) {
		return s.GRC.Control(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) grcUpdateControl(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.ControlUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.ControlView, error) {
		return s.GRC.UpdateControl(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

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

func (s *Server) grcControlScopes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []grc.Decision `json:"items"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VCtrlApplicability, r.PathValue("ref"), in, http.StatusOK)
}

func (s *Server) grcEvidenceList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.EvidenceList(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("status"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) grcCreateEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.EvidenceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.EvidenceView, error) {
		return s.GRC.CreateEvidence(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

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

func (s *Server) grcEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.EvidenceView, error) {
		return s.GRC.Evidence(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) grcValidate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.ValidateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.EvidenceView, error) {
		return s.GRC.Validate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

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

func (s *Server) grcLinks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.LinksView, error) {
		return s.GRC.RequirementLinks(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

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
