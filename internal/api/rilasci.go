package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Rilasci (docs/sviluppo/commit-elementi.md): gli elementi di un rilascio, lo stato di
// produzione di un elemento e dei suoi discendenti, le impostazioni dei rilasci (chiusura
// con le parole chiave, sezioni della certificazione) e la certificazione del rilascio.

func (s *Server) releaseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/scope", inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
			if s.dso == nil {
				return nil, engine.ErrNotFound
			}
			return s.dso.ScopeBoard(r.Context(), tx, actorOf(r, p))
		})
	}))
	mux.HandleFunc("POST /api/v1/devsecops/scope", inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in devsecops.ScopeInput
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
			if s.dso == nil {
				return nil, engine.ErrNotFound
			}
			err := s.dso.SetScope(r.Context(), tx, actorOf(r, p), in)
			return map[string]bool{"ok": err == nil}, err
		})
	}))
	mux.HandleFunc("GET /api/v1/devsecops/releases/{id}", inTenant(s.dsoRelease))
	mux.HandleFunc("GET /api/v1/elements/{ref}/production", inTenant(s.dsoElementProduction))
	mux.HandleFunc("GET /api/v1/devsecops/release-settings", inTenant(s.dsoReleaseSettings))
	mux.HandleFunc("PUT /api/v1/devsecops/release-settings", inTenant(s.dsoSaveReleaseSettings))
	mux.HandleFunc("GET /api/v1/devsecops/changes/{number}/certification", inTenant(s.dsoCertification))
	mux.HandleFunc("POST /api/v1/devsecops/changes/{number}/certification", inTenant(s.dsoGenerateCertification))
	mux.HandleFunc("POST /api/v1/ai/release-notes", inTenant(s.aiReleaseNotes))
	// Elenco dei rilasci, rilasci pianificati ed elementi collegati a mano (verifica per compiti,
	// tema «Rilasci»; devsecops/plans.go). Il POST su /devsecops/releases resta della pipeline.
	mux.HandleFunc("GET /api/v1/devsecops/releases", inTenant(s.dsoReleases))
	mux.HandleFunc("POST /api/v1/devsecops/release-plans", inTenant(s.dsoPlanRelease))
	mux.HandleFunc("POST /api/v1/devsecops/release-plans/{id}/cancel", inTenant(s.dsoCancelPlan))
	// Portare avanti un rilascio pianificato: modificarlo sul posto e registrarlo a mano (devsecops/plans_manual.go).
	mux.HandleFunc("PUT /api/v1/devsecops/release-plans/{id}", inTenant(s.dsoUpdatePlan))
	mux.HandleFunc("POST /api/v1/devsecops/release-plans/{id}/declare", inTenant(s.dsoDeclarePlan))
	mux.HandleFunc("PUT /api/v1/devsecops/releases/{id}/change", inTenant(s.dsoSetReleaseChange))
	mux.HandleFunc("POST /api/v1/devsecops/releases/{id}/void", inTenant(s.dsoVoidRelease))
	mux.HandleFunc("GET /api/v1/devsecops/asset-releases/form", inTenant(s.dsoAssetReleaseForm))
	mux.HandleFunc("POST /api/v1/devsecops/asset-releases", inTenant(s.dsoPlanAssetRelease))
	mux.HandleFunc("PUT /api/v1/devsecops/asset-releases/{id}", inTenant(s.dsoUpdateAssetRelease))
	mux.HandleFunc("POST /api/v1/devsecops/asset-releases/{id}/cancel", inTenant(s.dsoCancelAssetRelease))
	mux.HandleFunc("POST /api/v1/devsecops/releases/{id}/items", inTenant(s.dsoAddReleaseItem))
	mux.HandleFunc("POST /api/v1/devsecops/release-items/{id}/remove", inTenant(s.dsoRemoveReleaseItem))
}

func (s *Server) dsoReleases(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, offset := pageParams(r)
	f := devsecops.ReleaseFilter{Exact: q.Get("exact") == "1", Limit: limit, Offset: offset, Query: q.Get("q"), Change: q.Get("change"), Environment: q.Get("environment"), Status: q.Get("status"), Application: q.Get("application")}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.Releases(r.Context(), tx, actorOf(r, p), f)
	})
}

func (s *Server) dsoPlanRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.PlanInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.PlanRelease(r.Context(), tx, actorOf(r, p), in)
	})
}

type reasonInput struct {
	Reason string `json:"reason"`
}

func (s *Server) dsoCancelPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reasonInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.CancelPlan(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

func (s *Server) dsoUpdatePlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.PlanUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.UpdatePlan(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoSetReleaseChange collega o cambia il change di un rilascio già uscito: {"change", "request"}.
func (s *Server) dsoSetReleaseChange(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ReleaseChangeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.SetReleaseChange(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoVoidRelease annulla la registrazione a mano di un rilascio: {"reason"}.
func (s *Server) dsoVoidRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reasonInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.VoidRelease(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// dsoDeclarePlan registra a mano la versione pianificata: i motivi di un gate rosso arrivano nella lingua di chi legge.
func (s *Server) dsoDeclarePlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.DeclareInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.DeclarePlan(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) dsoAddReleaseItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ItemInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.AddReleaseItem(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) dsoRemoveReleaseItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reasonInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.RemoveReleaseItem(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

func (s *Server) dsoRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.ReleaseDetailOf(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

// dsoElementProduction: vale la visibilità dell'elemento (404 per chi non lo vede).
func (s *Server) dsoElementProduction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return &devsecops.Production{Items: []devsecops.ProductionItem{}}, nil
		}
		el, err := s.eng.Get(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.dso.ProductionOf(r.Context(), tx, actorOf(r, p), el.ID)
	})
}

func (s *Server) dsoReleaseSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.ReleaseSettingsOf(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) dsoSaveReleaseSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ReleaseSettingsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.SaveReleaseSettings(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) dsoCertification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.CertificationOf(r.Context(), tx, actorOf(r, p), r.PathValue("number"), r.URL.Query().Get("version"))
	})
}

func (s *Server) dsoGenerateCertification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.dso.GenerateCertification(r.Context(), tx, actorOf(r, p), r.PathValue("number"))
	})
}

// aiReleaseNotes: «Riscrivi per il business» (funzione Bozze). Gli elementi si leggono qui,
// con la visibilità di chi chiede; il client manda solo il rilascio e le indicazioni.
func (s *Server) aiReleaseNotes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Release string `json:"release"`
		Hint    string `json:"hint"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var notes ai.ReleaseNotesInput
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if s.dso == nil {
			return engine.ErrNotFound
		}
		d, err := s.dso.ReleaseDetailOf(r.Context(), tx, actorOf(r, p), in.Release)
		if err != nil {
			return err
		}
		notes.Release = d.Release.Service + " " + d.Release.Version + " (" + d.Release.Environment + ")"
		for _, it := range d.Items {
			notes.Items = append(notes.Items, ai.ReleaseNoteItem{Key: it.Key, Title: it.Title, Type: it.TypeName, Group: it.Group})
			notes.ElementIDs = append(notes.ElementIDs, it.ID)
		}
		return nil
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	notes.Hint = in.Hint
	res, err := s.ai.ReleaseNotes(r.Context(), p.TenantID, actorOf(r, p), s.memberLang(r, p), notes)
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// Il rilascio di un asset: più applicazioni con un solo change (devsecops/assetplans.go).

func (s *Server) dsoAssetReleaseForm(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.AssetReleaseFormOf(r.Context(), tx, actorOf(r, p), q.Get("asset"), q.Get("environment"), q.Get("id"))
	})
}

func (s *Server) dsoPlanAssetRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.AssetReleaseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.PlanAssetRelease(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) dsoUpdateAssetRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.AssetReleaseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return s.dso.UpdateAssetRelease(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) dsoCancelAssetRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reasonInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.dso == nil {
			return nil, engine.ErrNotFound
		}
		return map[string]any{"ok": true}, s.dso.CancelAssetRelease(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Reason)
	})
}
