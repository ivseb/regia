package reviews

import (
	"context"
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// ReviewsAIRoutes separa la proposta di risposte al questionario dalla decisione di chi le ha richieste.
func (s *Server) ReviewsAIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/reviews/{ref}/ai-proposals", shared.InTenant(s.reviewAIPropose))
	mux.HandleFunc("POST /api/v1/reviews/{ref}/ai-proposals/decide", shared.InTenant(s.reviewAIDecide))
}

type reviewAIOut struct {
	View   *reviews.View           `json:"view"`
	Result *ai.QuestionnaireResult `json:"result,omitempty"`
}

// reviewAIPropose chiede all'assistente AI le risposte proposte per una sezione del questionario e le salva come proposte in attesa.
// Se la funzione AI è spenta o il budget è esaurito risponde con l'errore dell'AI.
func (s *Server) reviewAIPropose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in aiProposeIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	actor := shared.ActorOf(r, p)
	ref := r.PathValue("ref")
	var qc *reviews.AIContext
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Member: p.MemberID}, func(tx pgx.Tx) error {
		// Prima la funzione: con l'AI spenta niente letture inutili.
		if _, _, err := s.Assistant.Resolve(r.Context(), tx, ai.FeatureQuestionnaire); err != nil {
			return err
		}
		var err error
		qc, err = s.Reviews.AIContext(r.Context(), tx, actor, ref, in.Section)
		return err
	})
	if err != nil {
		s.aiReviewsError(w, r, err)
		return
	}
	res, err := s.Assistant.Questionnaire(r.Context(), p.TenantID, actor, s.MemberLang(r, p), qc)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviewAIOut, error) {
		v, err := s.Reviews.SaveAIProposals(r.Context(), tx, actor, ref, res.Items)
		return &reviewAIOut{View: v, Result: res}, err
	})
}

// reviewAIDecide accetta o scarta le risposte proposte dall'assistente AI. Accettare equivale a rispondere: valgono i permessi sulla sezione e il controllo del valore.
func (s *Server) reviewAIDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in aiDecideIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	actor := shared.ActorOf(r, p)
	var d *reviews.AIDecided
	reviewJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reviewAIOut, error) {
		v, res, err := s.Reviews.DecideAIProposals(r.Context(), tx, actor, r.PathValue("ref"), in.Decisions)
		if err == nil {
			d = res
		}
		return &reviewAIOut{View: v}, err
	})
	if d != nil {
		s.Assistant.QuestionnaireDecided(r.Context(), p.TenantID, actor, d)
	}
}

// aiReviewsError: gli errori dell'AI (spenta, budget) come le altre funzioni, gli altri come le valutazioni.
func (s *Server) aiReviewsError(w http.ResponseWriter, r *http.Request, err error) {
	var ae *ai.Error
	var pe *ai.ProviderError
	if errors.As(err, &ae) || errors.As(err, &pe) || errors.Is(err, context.DeadlineExceeded) {
		s.AiError(w, r, err)
		return
	}
	s.ReviewsError(w, r, err)
}
