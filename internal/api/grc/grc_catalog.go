package grc

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/grc"
	"regia/internal/modules/grc/catalog"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// grcExportPackage scarica in JSON il pacchetto della conformità dell'organizzazione.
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

// grcImportPackage importa un pacchetto della conformità (JSON, fino a 8 MB); con publish=false le versioni restano in bozza.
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

// grcImportStarter importa un catalogo di partenza, e lo abilita salvo enable=false.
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

// grcImportCatalog importa il catalogo di una normativa da JSON, CSV o OSCAL.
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

// grcExportCatalog scarica il catalogo di una normativa in JSON, CSV o OSCAL (parametro format), anche di una versione precisa.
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
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="`+base+`.oscal.json"`)
		shared.WriteJSONFile[catalog.OSCALDocument](w, body)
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

// grcNewDraft crea una bozza di nuova versione di una normativa.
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

// grcDiscardDraft scarta la bozza di una normativa.
func (s *Server) grcDiscardDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.GRC.DiscardDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// grcDraftItem aggiunge o modifica un requisito nella bozza di una normativa.
func (s *Server) grcDraftItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.CatalogItem
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkDetail, error) {
		return s.GRC.DraftItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in, false)
	})
}

// grcRemoveDraftItem toglie dalla bozza di una normativa il requisito indicato dal parametro ref.
func (s *Server) grcRemoveDraftItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkDetail, error) {
		return s.GRC.DraftItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), grc.CatalogItem{Ref: r.URL.Query().Get("ref")}, true)
	})
}

// grcPublish pubblica la bozza di una normativa.
func (s *Server) grcPublish(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.FrameworkInfo, error) {
		return s.GRC.Publish(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// grcStatus cambia lo stato di una normativa.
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
