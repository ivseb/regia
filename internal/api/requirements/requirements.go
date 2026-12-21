package requirements

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

func (s *Server) requirementsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/requirements/inbox", shared.InTenant(s.requirementInbox))
	mux.HandleFunc("GET /api/v1/elements/{ref}/requirements", shared.InTenant(s.requirementMatrix))
	mux.HandleFunc("GET /api/v1/elements/{ref}/requirements.csv", shared.InTenant(s.requirementMatrixCSV))
	mux.HandleFunc("POST /api/v1/elements/{ref}/requirements", shared.InTenant(s.createRequirement))
	mux.HandleFunc("POST /api/v1/elements/{ref}/requirements/baseline", shared.InTenant(s.applyBaseline))
	mux.HandleFunc("GET /api/v1/requirements/{ref}", shared.InTenant(s.getRequirement))
	mux.HandleFunc("PATCH /api/v1/requirements/{ref}", shared.InTenant(s.updateRequirement))
	mux.HandleFunc("POST /api/v1/requirements/{ref}/cells/{impact}/ready", shared.InTenant(s.requirementReady))
	mux.HandleFunc("POST /api/v1/requirements/{ref}/cells/{impact}/verify", shared.InTenant(s.verifyRequirement))
	mux.HandleFunc("POST /api/v1/requirements/{ref}/exceptions", shared.InTenant(s.requestException))
	mux.HandleFunc("GET /api/v1/exceptions/{ref}", shared.InTenant(s.getException))
	mux.HandleFunc("PATCH /api/v1/exceptions/{ref}", shared.InTenant(s.updateException))
	// Gate di rilascio per le pipeline (devsecops.md §3.5): token API con release.read.
	mux.HandleFunc("GET /api/v1/release-gate", shared.Can(rbac.ReleaseRead, s.releaseGate))
	// Configurazione: cataloghi con baseline, livelli di rischio, politica delle deroghe.
	mux.HandleFunc("GET /api/v1/requirement-config", shared.InTenant(s.requirementConfig))
	mux.HandleFunc("PUT /api/v1/requirement-config/settings", shared.InTenant(s.updateRequirementSettings))
	mux.HandleFunc("PUT /api/v1/requirement-config/exception-policy", shared.InTenant(s.updateExceptionPolicy))
	mux.HandleFunc("GET /api/v1/requirement-config/export", shared.InTenant(s.exportRequirements))
	mux.HandleFunc("POST /api/v1/requirement-config/import", shared.InTenant(s.importRequirements))
	mux.HandleFunc("POST /api/v1/requirement-config/preview", shared.InTenant(s.previewBaseline))
	mux.HandleFunc("POST /api/v1/requirement-config/catalogs/validate", shared.InTenant(s.validateCatalog))
	mux.HandleFunc("GET /api/v1/requirement-config/catalogs/{key}", shared.InTenant(s.getCatalog))
	mux.HandleFunc("PUT /api/v1/requirement-config/catalogs/{key}/draft", shared.InTenant(s.saveCatalogDraft))
	mux.HandleFunc("DELETE /api/v1/requirement-config/catalogs/{key}/draft", shared.InTenant(s.discardCatalogDraft))
	mux.HandleFunc("POST /api/v1/requirement-config/catalogs/{key}/publish", shared.InTenant(s.publishCatalog))
}

// ReqJSON è tenantJSON con gli errori di validazione dei cataloghi.
func ReqJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	var out T
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		var inv *requirements.InvalidDefinition
		if errors.As(err, &inv) {
			shared.WriteProblemDetails(w, r, shared.Problem{Status: http.StatusUnprocessableEntity, Detail: inv.Error(), Code: "catalog.invalid", Problems: inv.Problems})
			return
		}
		s.EngineError(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	shared.WriteJSON(w, status, out)
}

func (s *Server) requirementInbox(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	limit, _ := shared.PageParams(r)
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, more, err := s.Requirements.InboxN(r.Context(), tx, shared.ActorOf(r, p), limit)
		return map[string]any{"items": items, "more": more}, err
	})
}

func matrixFilter(r *http.Request) requirements.MatrixFilter {
	q := r.URL.Query()
	return requirements.MatrixFilter{Team: q.Get("team"), Category: q.Get("category"), Status: q.Get("status")}
}

func (s *Server) requirementMatrix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// limit e offset (facoltativi) paginano le righe; senza, la matrice è intera come sempre.
	flt := matrixFilter(r)
	flt.Limit, flt.Offset = shared.PageParams(r)
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.Matrix, error) {
		return s.Requirements.Matrix(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), flt)
	})
}

func (s *Server) requirementMatrixCSV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var buf bytes.Buffer
	var name string
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		m, err := s.Requirements.Matrix(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), matrixFilter(r))
		if err != nil {
			return err
		}
		name = m.Request.Key
		if m.Impact != "" {
			name = m.Impact
		}
		return m.WriteCSV(&buf)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="requisiti-`+name+`-`+time.Now().Format(time.DateOnly)+`.csv"`)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) createRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.Create(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) applyBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Catalog string `json:"catalog"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		keys, err := s.Requirements.ApplyBaselines(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Catalog)
		return map[string]any{"created": keys}, err
	})
}

func (s *Server) getRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.View(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) updateRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.UpdateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.Update(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) requirementReady(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.ReadyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.Ready(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("impact"), in)
	})
}

func (s *Server) verifyRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.VerifyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.Verify(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("impact"), in)
	})
}

func (s *Server) requestException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.ExceptionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*requirements.ExceptionView, error) {
		return s.Requirements.RequestException(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) getException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.ExceptionView, error) {
		return s.Requirements.ExceptionView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) updateException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.ExceptionUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.ExceptionView, error) {
		return s.Requirements.UpdateException(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// releaseGate risponde sì o no con i motivi; la decisione finisce nell'audit (per questo la
// transazione non è di sola lettura, anche se la richiesta è un GET).
func (s *Server) releaseGate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.GateResult, error) {
		return s.Requirements.ReleaseGate(r.Context(), tx, shared.ActorOf(r, p), q.Get("application"), q.Get("request"))
	})
}

func (s *Server) requirementConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx, a := r.Context(), shared.ActorOf(r, p)
		catalogs, err := s.Requirements.Catalogs(ctx, tx, a)
		if err != nil {
			return nil, err
		}
		settings, err := s.Requirements.Settings(ctx, tx)
		if err != nil {
			return nil, err
		}
		policy, err := s.Requirements.GetPolicy(ctx, tx, a)
		if err != nil {
			return nil, err
		}
		teams, err := s.Reviews.Teams(ctx, tx, a)
		if err != nil {
			return nil, err
		}
		roles, err := engine.StakeholderRoleChoices(ctx, tx)
		if err != nil {
			return nil, err
		}
		if teams == nil {
			teams = []reviews.Team{}
		}
		canEdit, err := engine.CanConfigure(ctx, tx, a, engine.AreaRequirements, "", "")
		if err != nil {
			return nil, err
		}
		// I controlli DevSecOps da scegliere per la verifica da evidenza (prima la chiave
		// si scriveva a mano): quelli che le pipeline hanno mandato, quelli già usati dai requisiti e
		// quelli del catalogo di partenza.
		checks, err := requirements.CheckNames(ctx, tx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"catalogs": catalogs, "settings": settings, "policy": policy, "teams": teams, "roles": roles,
			"statuses": requirements.StatusLabels, "can_edit": canEdit, "checks": checks}, nil
	})
}

func (s *Server) updateRequirementSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.Settings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.Settings, error) {
		return s.Requirements.UpdateSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) updateExceptionPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Rules []approval.Rule `json:"rules"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VReqException, "", in, http.StatusOK)
}

func (s *Server) exportRequirements(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.Package, error) {
		return s.Requirements.Export(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) importRequirements(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, shared.MaxJSONBody))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "pacchetto troppo grande")
		return
	}
	pkg, err := requirements.ParsePackage(raw)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	publish := r.URL.Query().Get("publish") == "true"
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.ImportResult, error) {
		return s.Requirements.Import(r.Context(), tx, shared.ActorOf(r, p), pkg, publish)
	})
}

func (s *Server) previewBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Condition string `json:"condition"`
		Scope     string `json:"scope"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Requirements.PreviewCondition(r.Context(), tx, shared.ActorOf(r, p), in.Condition, in.Scope)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) validateCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Definition json.RawMessage `json:"definition"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	// È una lettura fatta in POST: non si avvisano le pagine aperte (events.go).
	shared.Quiet(r)
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ps, err := s.Requirements.ValidateDefinition(r.Context(), tx, shared.ActorOf(r, p), in.Definition)
		return map[string]any{"problems": ps}, err
	})
}

func (s *Server) getCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.Catalog, error) {
		return s.Requirements.GetCatalog(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

func (s *Server) saveCatalogDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Definition json.RawMessage `json:"definition"`
		Notes      string          `json:"notes"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.Catalog, error) {
		return s.Requirements.SaveDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Definition, in.Notes)
	})
}

func (s *Server) discardCatalogDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Requirements.DiscardDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

func (s *Server) publishCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Notes string `json:"notes"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.Catalog, error) {
		return s.Requirements.Publish(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Notes)
	})
}
