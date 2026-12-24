package reviews

import (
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
	mux.HandleFunc("GET /api/v1/review-config/areas", shared.InTenant(s.adviceAreas))
	mux.HandleFunc("PATCH /api/v1/review-config/areas/{key}", shared.InTenant(s.updateAdviceArea))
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

// reviewInbox elenca le valutazioni che aspettano chi chiama, per coda; `limit` fissa le voci per coda (di default le 300 più urgenti).
func (s *Server) reviewInbox(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	limit, _ := shared.PageParams(r) // facoltativo: voci per coda (di default le 300 più urgenti)
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.Inbox, error) {
		return s.Reviews.InboxN(r.Context(), tx, shared.ActorOf(r, p), limit)
	})
}

// reviewConfig restituisce la configurazione delle valutazioni: tipi, modelli, trigger, esiti di default e se chi chiama può configurare l'area (`can_edit`).
func (s *Server) reviewConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*configOut, error) {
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
		return &configOut{Types: types, Templates: templates, Triggers: triggers, OutcomesDefault: reviews.DefaultOutcomes, CanEdit: canEdit}, nil
	})
}

// adviceAreas elenca le competenze su cui l'organizzazione chiede pareri, con l'unità che le segue.
func (s *Server) adviceAreas(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*areasOut, error) {
		items, err := s.Reviews.Areas(r.Context(), tx, shared.ActorOf(r, p))
		return &areasOut{Items: items}, err
	})
}

// updateAdviceArea indica l'unità che dà un parere (vuota = da assegnare) o che quel parere non serve.
// Serve poter configurare tutta l'area; le valutazioni che aspettavano passano subito all'unità indicata.
func (s *Server) updateAdviceArea(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.AreaInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.Area, error) {
		return s.Reviews.UpdateArea(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

// exportReviews restituisce la configurazione delle valutazioni (tipi, modelli, trigger) come pacchetto da importare altrove.
func (s *Server) exportReviews(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.Package, error) {
		return s.Reviews.Export(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// importReviews importa un pacchetto di configurazione delle valutazioni: crea o aggiorna tipi e modelli e salva ogni modello come bozza.
// Con `?publish=true` pubblica anche i modelli.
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

// createReviewType crea un tipo di valutazione.
// Serve poter configurare tutta l'area o essere responsabile dell'unità valutatrice indicata.
func (s *Server) createReviewType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.TypeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*reviews.ReviewType, error) {
		return s.Reviews.CreateType(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// updateReviewType modifica un tipo di valutazione.
// Serve poter configurare quel tipo; per spostarlo su un'altra unità occorre essere responsabili anche di quella.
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
	var in definitionIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	d, err := reviews.DecodeDefinition(in.Definition)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*problemsOut, error) {
		ps, err := s.Reviews.ValidateDefinition(r.Context(), tx, shared.ActorOf(r, p), d)
		return &problemsOut{Problems: ps}, err
	})
}

// reviewDossierFields elenca i dati a cui si può legare una domanda (editor dei modelli).
func (s *Server) reviewDossierFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*dossierFieldsOut, error) {
		items, err := s.Reviews.DossierFields(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
		return &dossierFieldsOut{Fields: items}, err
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
	var in noteIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.ClearRevisit(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Note)
	})
}

// openReviewDispute apre il disaccordo sull'esito: la valutazione sale al livello sopra.
func (s *Server) openReviewDispute(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in noteIn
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

// templateFacts elenca i fatti disponibili al costruttore di condizioni dell'editor dei modelli.
func (s *Server) templateFacts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.TemplateFacts, error) {
		return s.Reviews.TemplateFacts(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

// getTemplate restituisce un modello di valutazione con le definizioni della versione corrente e della bozza.
func (s *Server) getTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.Template, error) {
		return s.Reviews.Template(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// getTemplateVersion restituisce una versione di un modello di valutazione per numero, per consultare quelle precedenti.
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

// saveTemplateDraft crea o sostituisce la bozza di un modello di valutazione; una chiave nuova crea il modello.
// Salva anche se la definizione ha errori, che tornano nella risposta: è la pubblicazione a rifiutarla.
func (s *Server) saveTemplateDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in draftIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.Template, error) {
		return s.Reviews.SaveTemplateDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Definition, in.Notes)
	})
}

// discardTemplateDraft scarta la bozza di un modello di valutazione.
func (s *Server) discardTemplateDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Reviews.DiscardTemplateDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// publishTemplate pubblica la bozza di un modello di valutazione.
// Le nuove valutazioni usano la nuova versione, quelle già aperte restano sulla loro.
func (s *Server) publishTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in notesIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.Template, error) {
		return s.Reviews.PublishTemplate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Notes)
	})
}

// elementReviews elenca le valutazioni di una richiesta (comprese quelle dei suoi impatti) o di un impatto, con i tipi che chi chiama può aprire.
func (s *Server) elementReviews(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.ElementReviews, error) {
		return s.Reviews.ForElement(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// openReview apre a mano una valutazione di un tipo su una richiesta o su un impatto.
// Possono farlo chi ha un ruolo di analisi sulla richiesta (o `element.write`) e i membri del team del tipo.
func (s *Server) openReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in openReviewIn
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

// getReview restituisce una valutazione con questionario, risposte, esito delle condizioni, prescrizioni e permessi di chi chiama.
func (s *Server) getReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.View(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// saveAnswers salva in parte le risposte di una valutazione (salvataggio automatico); un valore nullo cancella la risposta.
// Il primo salvataggio porta la valutazione dalla fase «da compilare» a quella di compilazione.
func (s *Server) saveAnswers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Le chiavi sono le domande del modello, scelte da chi lo configura, quindi la mappa resta.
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

// answerHistory restituisce la storia delle risposte di una valutazione, dalla più recente; con `?question=` solo quelle di una domanda.
func (s *Server) answerHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*historyOut, error) {
		items, err := s.Reviews.History(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("question"))
		return &historyOut{Items: items}, err
	})
}

// assignSection assegna una sezione del questionario a una persona; un identificativo vuoto toglie l'assegnazione.
// Possono farlo chi avvia il questionario e il team.
func (s *Server) assignSection(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in assignIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.Assign(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("section"), in.MemberID)
	})
}

// addPrescription aggiunge a mano una prescrizione a una valutazione. Lo fa il team durante l'esame.
func (s *Server) addPrescription(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.PrescriptionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.AddPrescription(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// updatePrescription conferma o scarta una prescrizione proposta, oppure ne corregge il testo. Lo fa il team.
func (s *Server) updatePrescription(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.PrescriptionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.UpdatePrescription(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("id"), in)
	})
}

// removePrescription toglie una prescrizione aggiunta a mano.
func (s *Server) removePrescription(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.RemovePrescription(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("id"))
	})
}

// decideReview registra l'esito di una valutazione. Lo fa il team (o il responsabile, se il tipo lo prevede) durante l'esame.
// Le proposte vanno prima confermate o scartate; un esito favorevole non ha prescrizioni accettate, uno «con prescrizioni» ne ha almeno una.
func (s *Server) decideReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reviews.DecisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviews.View, error) {
		return s.Reviews.Decide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}
