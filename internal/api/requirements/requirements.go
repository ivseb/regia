package requirements

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine"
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

// requirementInbox elenca le celle del requisito da verificare per cui chi chiama è verificatore e che non ha realizzato (né il suo team), dalla più vecchia.
// `limit` fissa il numero di voci.
func (s *Server) requirementInbox(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	limit, _ := shared.PageParams(r)
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (inboxResponse, error) {
		items, more, err := s.Requirements.InboxN(r.Context(), tx, shared.ActorOf(r, p), limit)
		return inboxResponse{Items: items, More: more}, err
	})
}

func matrixFilter(r *http.Request) requirements.MatrixFilter {
	q := r.URL.Query()
	return requirements.MatrixFilter{Team: q.Get("team"), Category: q.Get("category"), Status: q.Get("status")}
}

// requirementMatrix restituisce la matrice dei requisiti di una richiesta o, indicando un impatto, solo la colonna di quell'impatto.
// I parametri `limit` e `offset` paginano le righe; senza, la matrice è intera.
func (s *Server) requirementMatrix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// limit e offset (facoltativi) paginano le righe; senza, la matrice è intera come sempre.
	flt := matrixFilter(r)
	flt.Limit, flt.Offset = shared.PageParams(r)
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.Matrix, error) {
		return s.Requirements.Matrix(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), flt)
	})
}

// requirementMatrixCSV scarica la matrice dei requisiti di una richiesta o di un impatto come file CSV.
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

// createRequirement inserisce a mano un requisito su una richiesta (di applicazione indicando l'impatto) o su un impatto.
func (s *Server) createRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.Create(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// applyBaseline applica a mano le baseline di un catalogo a una richiesta o a un impatto e restituisce le chiavi dei requisiti creati.
// Serve poter creare requisiti; vale anche per le richieste già oltre la fase della regola.
func (s *Server) applyBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in applyBaselineRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (applyBaselineResponse, error) {
		keys, err := s.Requirements.ApplyBaselines(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Catalog)
		return applyBaselineResponse{Created: keys}, err
	})
}

// getRequirement restituisce un requisito con le sue celle, una per impatto.
func (s *Server) getRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.View(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// updateRequirement modifica il criterio di verifica di un requisito.
func (s *Server) updateRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.UpdateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.Update(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// requirementReady segna come realizzata la cella di un requisito su un impatto e avvisa i verificatori.
// Lo fanno il team dell'impatto, il responsabile del requisito o chi ha `element.write`.
func (s *Server) requirementReady(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.ReadyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.Ready(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("impact"), in)
	})
}

// verifyRequirement registra la verifica firmata della cella di un requisito su un impatto.
// Può farla solo un verificatore del requisito che non l'ha realizzata e non fa parte del team dell'impatto. Con esito positivo la cella è verificata; con esito negativo (la motivazione è obbligatoria) torna da realizzare.
func (s *Server) verifyRequirement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.VerifyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.View, error) {
		return s.Requirements.Verify(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("impact"), in)
	})
}

// requestException crea una deroga a un requisito e, salvo `submit=false`, ne chiede subito l'approvazione.
// La chiede chi realizza: il responsabile del requisito, il team dell'impatto o chi ha `element.write`.
func (s *Server) requestException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.ExceptionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*requirements.ExceptionView, error) {
		return s.Requirements.RequestException(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// getException restituisce una deroga.
func (s *Server) getException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.ExceptionView, error) {
		return s.Requirements.ExceptionView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// updateException modifica motivazione, rischio, scadenza e misure di una deroga in bozza. Solo chi l'ha chiesta.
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

// requirementConfig restituisce la configurazione dei requisiti: cataloghi, impostazioni e politica delle deroghe, team, ruoli, controlli DevSecOps da scegliere e se chi chiama può configurare (`can_edit`).
func (s *Server) requirementConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*configResponse, error) {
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
		return &configResponse{Catalogs: catalogs, Settings: settings, Policy: policy, Teams: teams, Roles: roles,
			Statuses: requirements.StatusLabels, CanEdit: canEdit, Checks: checks}, nil
	})
}

// updateRequirementSettings salva livelli di rischio, durata massima e preavviso delle deroghe. Serve `process.admin`.
func (s *Server) updateRequirementSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.Settings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.Settings, error) {
		return s.Requirements.UpdateSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// updateExceptionPolicy salva le regole della politica di approvazione delle deroghe. Serve `process.admin`.
// Una modifica sensibile di chi non amministra l'organizzazione diventa una proposta da approvare (risposta 202).
// Ogni regola ha almeno un passo con approvatori esistenti: una deroga non si approva da sola.
func (s *Server) updateExceptionPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in updateExceptionPolicyRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VReqException, "", in, http.StatusOK)
}

// exportRequirements restituisce la configurazione dei requisiti (impostazioni, politica, cataloghi) come pacchetto da importare altrove.
func (s *Server) exportRequirements(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.Package, error) {
		return s.Requirements.Export(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// importRequirements importa un pacchetto di configurazione dei requisiti: impostazioni e politica se presenti, ogni catalogo come bozza.
// Con `?publish=true` pubblica anche i cataloghi.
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

// previewBaseline mostra su quali applicazioni o richieste aperte (secondo `scope`) una condizione di baseline è vera, con i valori dei fatti usati. Non scrive niente.
func (s *Server) previewBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in previewBaselineRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (previewBaselineResponse, error) {
		items, err := s.Requirements.PreviewCondition(r.Context(), tx, shared.ActorOf(r, p), in.Condition, in.Scope)
		return previewBaselineResponse{Items: items}, err
	})
}

// validateCatalog controlla la definizione di un catalogo senza salvarla e restituisce i problemi trovati.
func (s *Server) validateCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in validateCatalogRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	// È una lettura fatta in POST: non si avvisano le pagine aperte (events.go).
	shared.Quiet(r)
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (validateCatalogResponse, error) {
		ps, err := s.Requirements.ValidateDefinition(r.Context(), tx, shared.ActorOf(r, p), in.Definition)
		return validateCatalogResponse{Problems: ps}, err
	})
}

// getCatalog restituisce un catalogo di requisiti con la versione corrente e l'eventuale bozza.
func (s *Server) getCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requirements.Catalog, error) {
		return s.Requirements.GetCatalog(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// saveCatalogDraft salva la bozza di un catalogo di requisiti, creandola se non c'è.
// La bozza può avere errori: li ferma la pubblicazione.
func (s *Server) saveCatalogDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in saveCatalogDraftRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.Catalog, error) {
		return s.Requirements.SaveDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Definition, in.Notes)
	})
}

// discardCatalogDraft scarta la bozza di un catalogo di requisiti.
func (s *Server) discardCatalogDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ReqJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Requirements.DiscardDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// publishCatalog pubblica la bozza di un catalogo di requisiti.
// Le baseline applicate da ora usano la nuova versione; i requisiti già creati restano con la loro.
func (s *Server) publishCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in publishCatalogRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ReqJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*requirements.Catalog, error) {
		return s.Requirements.Publish(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Notes)
	})
}
