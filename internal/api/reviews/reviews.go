package reviews

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) reviewsHandlers(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/reviews/inbox", shared.InTenant(s.reviewInbox))
	mux.HandleFunc("GET /api/v1/review-config", shared.InTenant(s.reviewConfig))
	mux.HandleFunc("GET /api/v1/review-config/export", shared.InTenant(s.exportReviews))
	mux.HandleFunc("POST /api/v1/review-config/import", shared.InTenant(s.importReviews))
	mux.HandleFunc("POST /api/v1/review-config/types", shared.InTenant(s.createReviewType))
	mux.HandleFunc("PATCH /api/v1/review-config/types/{id}", shared.InTenant(s.updateReviewType))
	mux.HandleFunc("GET /api/v1/review-config/template-facts", shared.InTenant(s.templateFacts))
	mux.HandleFunc("POST /api/v1/review-config/templates/validate", shared.InTenant(s.validateTemplate))
	mux.HandleFunc("GET /api/v1/review-config/templates/{key}", shared.InTenant(s.getTemplate))
	mux.HandleFunc("GET /api/v1/review-config/templates/{key}/versions/{n}", shared.InTenant(s.getTemplateVersion))
	mux.HandleFunc("PUT /api/v1/review-config/templates/{key}/draft", shared.InTenant(s.saveTemplateDraft))
	mux.HandleFunc("DELETE /api/v1/review-config/templates/{key}/draft", shared.InTenant(s.discardTemplateDraft))
	mux.HandleFunc("POST /api/v1/review-config/templates/{key}/publish", shared.InTenant(s.publishTemplate))
	mux.HandleFunc("GET /api/v1/elements/{ref}/reviews", shared.InTenant(s.elementReviews))
	mux.HandleFunc("POST /api/v1/elements/{ref}/reviews", shared.InTenant(s.openReview))
	mux.HandleFunc("GET /api/v1/reviews/{ref}", shared.InTenant(s.getReview))
	mux.HandleFunc("PUT /api/v1/reviews/{ref}/answers", shared.InTenant(s.saveAnswers))
	mux.HandleFunc("GET /api/v1/reviews/{ref}/history", shared.InTenant(s.answerHistory))
	mux.HandleFunc("PUT /api/v1/reviews/{ref}/assignments/{section}", shared.InTenant(s.assignSection))
	mux.HandleFunc("POST /api/v1/reviews/{ref}/prescriptions", shared.InTenant(s.addPrescription))
	mux.HandleFunc("PATCH /api/v1/reviews/{ref}/prescriptions/{id}", shared.InTenant(s.updatePrescription))
	mux.HandleFunc("DELETE /api/v1/reviews/{ref}/prescriptions/{id}", shared.InTenant(s.removePrescription))
	mux.HandleFunc("POST /api/v1/reviews/{ref}/decision", shared.InTenant(s.decideReview))
	mux.HandleFunc("POST /api/v1/reviews/{ref}/dossier/refresh", shared.InTenant(s.refreshReviewDossier))
	mux.HandleFunc("POST /api/v1/reviews/{ref}/revisit/clear", shared.InTenant(s.clearReviewRevisit))
	mux.HandleFunc("POST /api/v1/reviews/{ref}/dispute", shared.InTenant(s.openReviewDispute))
	mux.HandleFunc("POST /api/v1/reviews/{ref}/dispute/decision", shared.InTenant(s.decideReviewDispute))
	mux.HandleFunc("GET /api/v1/review-config/dossier-fields", shared.InTenant(s.reviewDossierFields))
}

// ReviewsError aggiunge ai casi comuni i problemi di validazione dei modelli.
func (s *Server) ReviewsError(w http.ResponseWriter, r *http.Request, err error) {
	var inv *reviews.InvalidDefinition
	if errors.As(err, &inv) {
		shared.WriteProblemDetails(w, r, shared.Problem{Status: http.StatusUnprocessableEntity, Detail: inv.Error(), Code: "questionnaire.invalid", Problems: inv.Problems})
		return
	}
	s.EngineError(w, r, err)
}

// reviewJSON è tenantJSON con gli errori dei modelli.
func reviewJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	var out T
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		s.ReviewsError(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	shared.WriteJSON(w, status, out)
}

func (s *Server) reviewInbox(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	limit, _ := shared.PageParams(r) // facoltativo: voci per coda (di default le 300 più urgenti)
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.Inbox, error) {
		return s.Reviews.InboxN(r.Context(), tx, shared.ActorOf(r, p), limit)
	})
}

func (s *Server) reviewConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx, a := r.Context(), shared.ActorOf(r, p)
		types, err := s.Reviews.Types(ctx, tx, a)
		if err != nil {
			return nil, err
		}
		templates, err := s.Reviews.Templates(ctx, tx, a)
		if err != nil {
			return nil, err
		}
		triggers, err := s.Reviews.Triggers(ctx, tx, a)
		if err != nil {
			return nil, err
		}
		// can_edit: configura tutta l'area (importazione, nuovi modelli). Chi è solo
		// responsabile di un'unità che valuta o di un modello trova can_edit su quel tipo o modello.
		canEdit, err := engine.CanConfigure(ctx, tx, a, engine.AreaReviews, "", "")
		if err != nil {
			return nil, err
		}
		return map[string]any{"types": types, "templates": templates,
			"triggers": triggers, "outcomes_default": reviews.DefaultOutcomes, "can_edit": canEdit}, nil
	})
}

func (s *Server) exportReviews(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.Package, error) {
		return s.Reviews.Export(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) importReviews(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, shared.MaxJSONBody))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "pacchetto troppo grande")
		return
	}
	pkg, err := reviews.ParsePackage(raw)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	publish := r.URL.Query().Get("publish") == "true"
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.ImportResult, error) {
		return s.Reviews.Import(r.Context(), tx, shared.ActorOf(r, p), pkg, publish)
	})
}

func (s *Server) createReviewType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.TypeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*reviews.ReviewType, error) {
		return s.Reviews.CreateType(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) updateReviewType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.TypeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.ReviewType, error) {
		return s.Reviews.UpdateType(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// validateTemplate controlla una definizione senza salvarla (per l'editor).
func (s *Server) validateTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Definition json.RawMessage `json:"definition"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	d, err := reviews.DecodeDefinition(in.Definition)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ps, err := s.Reviews.ValidateDefinition(r.Context(), tx, shared.ActorOf(r, p), d)
		return map[string]any{"problems": ps}, err
	})
}

// reviewDossierFields elenca i dati a cui si può legare una domanda (editor dei modelli).
func (s *Server) reviewDossierFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Reviews.DossierFields(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
		return map[string]any{"fields": items}, err
	})
}

// refreshReviewDossier rilegge i dati del dossier e precompila le domande ancora vuote.
func (s *Server) refreshReviewDossier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.RefreshDossier(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// clearReviewRevisit toglie il segno «da rivedere» con una nota.
func (s *Server) clearReviewRevisit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.ClearRevisit(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Note)
	})
}

// openReviewDispute apre il disaccordo sull'esito: la valutazione sale al livello sopra.
func (s *Server) openReviewDispute(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.OpenDispute(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Note)
	})
}

// decideReviewDispute è la decisione del livello sopra: l'esito confermato o cambiato.
func (s *Server) decideReviewDispute(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.DecisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.DecideDispute(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) templateFacts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.TemplateFacts, error) {
		return s.Reviews.TemplateFacts(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) getTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.Template, error) {
		return s.Reviews.Template(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

func (s *Server) getTemplateVersion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid", "numero di versione non valido")
		return
	}
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.TemplateVersion, error) {
		return s.Reviews.TemplateVersionByNumber(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), n)
	})
}

func (s *Server) saveTemplateDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Definition json.RawMessage `json:"definition"`
		Notes      string          `json:"notes"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.Template, error) {
		return s.Reviews.SaveTemplateDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Definition, in.Notes)
	})
}

func (s *Server) discardTemplateDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Reviews.DiscardTemplateDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

func (s *Server) publishTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Notes string `json:"notes"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.Template, error) {
		return s.Reviews.PublishTemplate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Notes)
	})
}

func (s *Server) elementReviews(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.ElementReviews, error) {
		return s.Reviews.ForElement(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) openReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Type   string `json:"type"`
		Impact string `json:"impact"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*reviews.View, error) {
		el, err := s.Reviews.OpenManual(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Type, in.Impact)
		if err != nil {
			return nil, err
		}
		return s.Reviews.View(r.Context(), tx, shared.ActorOf(r, p), el.ID)
	})
}

func (s *Server) getReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.View(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) saveAnswers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Answers map[string]any `json:"answers"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.SaveAnswers(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Answers)
	})
}

func (s *Server) answerHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Reviews.History(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("question"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) assignSection(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.Assign(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("section"), in.MemberID)
	})
}

func (s *Server) addPrescription(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.PrescriptionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.AddPrescription(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) updatePrescription(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.PrescriptionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.UpdatePrescription(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("id"), in)
	})
}

func (s *Server) removePrescription(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.RemovePrescription(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("id"))
	})
}

func (s *Server) decideReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.DecisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.Decide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}
