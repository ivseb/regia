package devsecops

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) releaseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/scope", shared.InTenant(s.scopeBoard))
	mux.HandleFunc("POST /api/v1/devsecops/scope", shared.InTenant(s.setScope))
	mux.HandleFunc("GET /api/v1/devsecops/releases/{id}", shared.InTenant(s.dsoRelease))
	mux.HandleFunc("GET /api/v1/elements/{ref}/production", shared.InTenant(s.dsoElementProduction))
	mux.HandleFunc("GET /api/v1/devsecops/release-settings", shared.InTenant(s.dsoReleaseSettings))
	mux.HandleFunc("PUT /api/v1/devsecops/release-settings", shared.InTenant(s.dsoSaveReleaseSettings))
	mux.HandleFunc("GET /api/v1/devsecops/changes/{number}/certification", shared.InTenant(s.dsoCertification))
	mux.HandleFunc("POST /api/v1/devsecops/changes/{number}/certification", shared.InTenant(s.dsoGenerateCertification))
	mux.HandleFunc("POST /api/v1/ai/release-notes", shared.InTenant(s.aiReleaseNotes))
	// Elenco dei rilasci, rilasci pianificati ed elementi collegati a mano (
	// tema «Rilasci»; devsecops/plans.go). Il POST su /devsecops/releases resta della pipeline.
	mux.HandleFunc("GET /api/v1/devsecops/releases", shared.InTenant(s.dsoReleases))
	mux.HandleFunc("POST /api/v1/devsecops/release-plans", shared.InTenant(s.dsoPlanRelease))
	mux.HandleFunc("POST /api/v1/devsecops/release-plans/{id}/cancel", shared.InTenant(s.dsoCancelPlan))
	// Portare avanti un rilascio pianificato: modificarlo sul posto e registrarlo a mano (devsecops/plans_manual.go).
	mux.HandleFunc("PUT /api/v1/devsecops/release-plans/{id}", shared.InTenant(s.dsoUpdatePlan))
	mux.HandleFunc("POST /api/v1/devsecops/release-plans/{id}/declare", shared.InTenant(s.dsoDeclarePlan))
	mux.HandleFunc("PUT /api/v1/devsecops/releases/{id}/change", shared.InTenant(s.dsoSetReleaseChange))
	mux.HandleFunc("POST /api/v1/devsecops/releases/{id}/void", shared.InTenant(s.dsoVoidRelease))
	mux.HandleFunc("GET /api/v1/devsecops/asset-releases/form", shared.InTenant(s.dsoAssetReleaseForm))
	mux.HandleFunc("POST /api/v1/devsecops/asset-releases", shared.InTenant(s.dsoPlanAssetRelease))
	mux.HandleFunc("PUT /api/v1/devsecops/asset-releases/{id}", shared.InTenant(s.dsoUpdateAssetRelease))
	mux.HandleFunc("POST /api/v1/devsecops/asset-releases/{id}/cancel", shared.InTenant(s.dsoCancelAssetRelease))
	mux.HandleFunc("POST /api/v1/devsecops/releases/{id}/items", shared.InTenant(s.dsoAddReleaseItem))
	mux.HandleFunc("POST /api/v1/devsecops/release-items/{id}/remove", shared.InTenant(s.dsoRemoveReleaseItem))
}

// dsoReleases elenca i rilasci della pipeline e quelli pianificati non ancora agganciati, a pagine, con filtri
// per testo, change, ambiente, stato e applicazione; sort ordina (application, status, date, manual; con «-» davanti, decrescente).
func (s *Server) dsoReleases(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, offset := shared.PageParams(r)
	f := devsecops.ReleaseFilter{Exact: q.Get("exact") == "1", Limit: limit, Offset: offset, Query: q.Get("q"), Change: q.Get("change"), Environment: q.Get("environment"), Status: q.Get("status"), Application: q.Get("application")}
	f.Sort, f.Desc = shared.SortParam(r)
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.Releases(r.Context(), tx, shared.ActorOf(r, p), f)
	})
}

// dsoPlanRelease pianifica un rilascio (201). Se la pipeline ha già dichiarato la stessa versione, il piano si
// aggancia subito.
func (s *Server) dsoPlanRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.PlanInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.PlanRelease(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

type reasonInput struct {
	Reason string `json:"reason"`
}

// dsoCancelPlan annulla un rilascio pianificato non ancora agganciato, con il motivo; l'annullamento resta nel
// registro.
func (s *Server) dsoCancelPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reasonInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.CancelPlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// dsoUpdatePlan modifica un rilascio pianificato finché la pipeline o la registrazione a mano non l'ha portato
// avanti; la modifica resta nel registro.
func (s *Server) dsoUpdatePlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.PlanUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.UpdatePlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoSetReleaseChange collega o cambia il change di un rilascio già uscito: {"change", "request"}.
func (s *Server) dsoSetReleaseChange(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ReleaseChangeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.SetReleaseChange(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoVoidRelease annulla la registrazione a mano di un rilascio: {"reason"}.
func (s *Server) dsoVoidRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reasonInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.VoidRelease(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// dsoDeclarePlan registra a mano la versione pianificata: i motivi di un gate rosso arrivano nella lingua di chi legge.
func (s *Server) dsoDeclarePlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.DeclareInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.DeclarePlan(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoAddReleaseItem collega a mano un elemento a un rilascio, della pipeline o pianificato (201).
func (s *Server) dsoAddReleaseItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ItemInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.AddReleaseItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoRemoveReleaseItem toglie un elemento collegato a mano a un rilascio, con il motivo; la riga resta, con
// chi l'ha tolto e perché.
func (s *Server) dsoRemoveReleaseItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reasonInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.RemoveReleaseItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// dsoRelease legge un rilascio con gli elementi che contiene; l'identificativo può essere anche quello di un
// rilascio pianificato.
func (s *Server) dsoRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.ReleaseDetailOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// dsoElementProduction: vale la visibilità dell'elemento (404 per chi non lo vede).
func (s *Server) dsoElementProduction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return &devsecops.Production{Items: []devsecops.ProductionItem{}}, nil
		}
		el, err := s.Engine.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.DevSecOps.ProductionOf(r.Context(), tx, shared.ActorOf(r, p), el.ID)
	})
}

// dsoReleaseSettings legge le impostazioni dei rilasci.
func (s *Server) dsoReleaseSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ReleaseSettingsOf(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// dsoSaveReleaseSettings salva le impostazioni dei rilasci.
func (s *Server) dsoSaveReleaseSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ReleaseSettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SaveReleaseSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// dsoCertification restituisce la certificazione di un change, quella dal vivo o, con version, l'istantanea
// generata in precedenza.
func (s *Server) dsoCertification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.CertificationOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("number"), r.URL.Query().Get("version"))
	})
}

// dsoGenerateCertification congela i dati dal vivo di un change in una nuova versione della certificazione e
// registra l'evidenza (201).
func (s *Server) dsoGenerateCertification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.GenerateCertification(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("number"))
	})
}

// aiReleaseNotes: «Riscrivi per il business» (funzione Bozze). Gli elementi si leggono qui,
// con la visibilità di chi chiede; il client manda solo il rilascio e le indicazioni.
func (s *Server) aiReleaseNotes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Release string `json:"release"`
		Hint    string `json:"hint"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var notes ai.ReleaseNotesInput
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if s.DevSecOps == nil {
			return engine.ErrNotFound
		}
		d, err := s.DevSecOps.ReleaseDetailOf(r.Context(), tx, shared.ActorOf(r, p), in.Release)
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
		s.EngineError(w, r, err)
		return
	}
	notes.Hint = in.Hint
	res, err := s.Assistant.ReleaseNotes(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), notes)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// dsoAssetReleaseForm prepara i dati del modulo di rilascio di un'applicazione: per applicazione (asset) e
// ambiente, oppure per il rilascio da modificare (id).
func (s *Server) dsoAssetReleaseForm(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.AssetReleaseFormOf(r.Context(), tx, shared.ActorOf(r, p), q.Get("asset"), q.Get("environment"), q.Get("id"))
	})
}

// dsoPlanAssetRelease pianifica il rilascio di un'applicazione (201).
func (s *Server) dsoPlanAssetRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.AssetReleaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.PlanAssetRelease(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// dsoUpdateAssetRelease cambia data, nota e contenuto di un rilascio di un'applicazione; ciò che è già
// arrivato dalla pipeline non si tocca.
func (s *Server) dsoUpdateAssetRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.AssetReleaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.UpdateAssetRelease(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// dsoCancelAssetRelease annulla il rilascio di un'applicazione, con il motivo: ciò che non è ancora arrivato
// dalla pipeline non è più previsto.
func (s *Server) dsoCancelAssetRelease(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reasonInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return okOut{OK: true}, s.DevSecOps.CancelAssetRelease(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// scopeBoard elenca i piani di rilascio aperti con il loro perimetro, escludendo gli spazi nascosti a chi legge.
func (s *Server) scopeBoard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.ScopeBoard(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// setScope applica un'azione sul perimetro o sulle nomine di un piano di rilascio e risponde `{"ok": true}`. Su un piano consolidato la variazione è del responsabile e richiede una motivazione.
func (s *Server) setScope(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ScopeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DevSecOps == nil {
			return nil, engine.ErrNotFound
		}
		err := s.DevSecOps.SetScope(r.Context(), tx, shared.ActorOf(r, p), in)
		return map[string]bool{"ok": err == nil}, err
	})
}
