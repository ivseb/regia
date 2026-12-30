package demand

import (
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Domande aperte e verifica della stima di una richiesta.
func (s *Server) questionRoutes(mux *http.ServeMux) {
	const base = "/api/v1/demand/requests/{ref}"
	mux.HandleFunc("GET "+base+"/questions", shared.InTenant(s.listQuestions))
	mux.HandleFunc("POST "+base+"/questions", shared.InTenant(s.askQuestion))
	mux.HandleFunc("GET /api/v1/demand/questions", shared.InTenant(s.questionsForMe))
	mux.HandleFunc("PATCH /api/v1/demand/questions/{id}", shared.InTenant(s.changeQuestion))
	mux.HandleFunc("PUT /api/v1/demand/questions/{id}/answer", shared.InTenant(s.answerQuestion))
	mux.HandleFunc("DELETE /api/v1/demand/questions/{id}", shared.InTenant(s.dropQuestion))
	mux.HandleFunc("PUT "+base+"/estimate-check", shared.InTenant(s.checkEstimate))
	mux.HandleFunc("PUT "+base+"/estimate-proposal", shared.InTenant(s.proposeEstimate))
	mux.HandleFunc("DELETE "+base+"/estimate-proposal", shared.InTenant(s.withdrawEstimate))
	mux.HandleFunc("PUT "+base+"/estimate-proposal/answer", shared.InTenant(s.answerEstimate))
}

// change esegue una modifica e risponde senza corpo.
func (s *Server) change(w http.ResponseWriter, r *http.Request, p *auth.Principal, do func(tx pgx.Tx, actor engine.Actor) error) {
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error { return do(tx, shared.ActorOf(r, p)) })
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listQuestions elenca le domande della richiesta, prima quelle senza risposta.
func (s *Server) listQuestions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out demand.Questions
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		actor := shared.ActorOf(r, p)
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return err
		}
		if el.TypeKey != demand.TypeKey {
			return engine.ErrNotFound
		}
		out, err = s.Demand.QuestionsOf(r.Context(), tx, actor, el)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// questionForMe è una domanda che aspetta la risposta di chi guarda.
type questionForMe struct {
	ID       string    `json:"id"`
	Question string    `json:"question"`
	AskedBy  string    `json:"asked_by"`
	AskedAt  time.Time `json:"asked_at"`
}

// requestToAnswer è una richiesta con le domande che aspettano chi guarda, dalla più vecchia.
type requestToAnswer struct {
	Key       string          `json:"key"`
	Title     string          `json:"title"`
	Questions []questionForMe `json:"questions"`
}

// requestsToAnswer sono le richieste con domande per chi guarda; quelle che non può vedere non ci sono.
type requestsToAnswer struct {
	Items []requestToAnswer `json:"items"`
}

// questionsForMe elenca le domande affidate a chi guarda e senza risposta, raccolte per richiesta: il portale le mostra da
// qui, senza leggere tutto «Da fare».
func (s *Server) questionsForMe(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requestsToAnswer, error) {
		list, err := s.Demand.QuestionsToAnswer(r.Context(), tx, shared.ActorOf(r, p))
		if err != nil {
			return nil, err
		}
		out := &requestsToAnswer{Items: make([]requestToAnswer, len(list))}
		for i, w := range list {
			item := requestToAnswer{Key: w.Element.Key, Title: w.Element.Title, Questions: make([]questionForMe, len(w.Questions))}
			for j, q := range w.Questions {
				item.Questions[j] = questionForMe{ID: q.ID, Question: q.Question, AskedBy: q.By, AskedAt: q.At}
			}
			out.Items[i] = item
		}
		return out, nil
	})
}

// askQuestion aggiunge una domanda alla richiesta e avvisa chi deve rispondere.
func (s *Server) askQuestion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.NewQuestion
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		return s.Demand.AskQuestion(r.Context(), tx, actor, r.PathValue("ref"), in)
	})
}

// changeQuestion corregge una domanda o la affida a un'altra persona.
func (s *Server) changeQuestion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.NewQuestion
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		return s.Demand.ChangeQuestion(r.Context(), tx, actor, r.PathValue("id"), in)
	})
}

// questionAnswer è la risposta a una domanda; vuota la riapre.
type questionAnswer struct {
	Answer string `json:"answer"`
}

// answerQuestion scrive la risposta a una domanda, o la riapre se è vuota.
func (s *Server) answerQuestion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in questionAnswer
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		return s.Demand.AnswerQuestion(r.Context(), tx, actor, r.PathValue("id"), in.Answer)
	})
}

// dropQuestion toglie una domanda.
func (s *Server) dropQuestion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		return s.Demand.DropQuestion(r.Context(), tx, actor, r.PathValue("id"))
	})
}

// estimateConfirm conferma la stima letta (low_cents e high_cents sono gli importi che la persona aveva davanti).
type estimateConfirm struct {
	Verified bool   `json:"verified"`
	Low      *int64 `json:"low_cents"`
	High     *int64 `json:"high_cents"`
}

// checkEstimate conferma la stima della richiesta, o toglie la conferma.
func (s *Server) checkEstimate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in estimateConfirm
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		return s.Demand.VerifyEstimate(r.Context(), tx, actor, r.PathValue("ref"), in.Verified, in.Low, in.High)
	})
}

// newEstimateProposal è la stima di chi non è d'accordo con quella della richiesta, con il perché.
type newEstimateProposal struct {
	Low    *int64 `json:"low_cents"`
	High   int64  `json:"high_cents"`
	Reason string `json:"reason"`
}

// proposeEstimate propone una stima diversa a chi segue la richiesta.
func (s *Server) proposeEstimate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in newEstimateProposal
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		return s.Demand.ProposeEstimate(r.Context(), tx, actor, r.PathValue("ref"), in.Low, in.High, in.Reason)
	})
}

// withdrawEstimate ritira la propria proposta di stima.
func (s *Server) withdrawEstimate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		return s.Demand.WithdrawEstimate(r.Context(), tx, actor, r.PathValue("ref"))
	})
}

// answerEstimate usa la stima proposta, o tiene quella della richiesta con il motivo.
func (s *Server) answerEstimate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.EstimateAnswer
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		return s.Demand.AnswerEstimate(r.Context(), tx, actor, r.PathValue("ref"), in)
	})
}
