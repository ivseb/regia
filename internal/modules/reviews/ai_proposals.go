package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/clip"
	"regia/internal/platform/sqlval"
)

// Proposte dell'AI per le risposte (funzione «questionnaires»): restano finché chi le ha chieste non
// decide, e le vede solo lui (vengono da fonti lette con i suoi permessi). Accettare scrive la
// risposta con la sorgente «ai» e l'origine (accettata o cambiata e accettata), con i permessi
// e le regole di sempre: punteggio, prescrizioni e requisiti si aggiornano come per ogni risposta.

// Gradi di confidenza.
const (
	ConfHigh = "high"
	ConfMid  = "medium"
	ConfLow  = "low"
	ConfNone = "none" // nessuna fonte: da compilare a mano
)

// AISource è la fonte citata da una proposta. Kind: answer (risposta confermata della stessa
// applicazione), similar (di un'applicazione simile), page (pagina Knowledge), fact (fatto del
// grafo), attachment (allegato). Key è l'elemento da aprire; Question la domanda della
// valutazione citata (per l'ancora); Detail il valore, il nome del fatto o del file.
type AISource struct {
	Kind     string `json:"kind"`
	Key      string `json:"key,omitempty"`
	Title    string `json:"title,omitempty"`
	Question string `json:"question,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// AIProposalInput è una proposta da conservare (già controllata dal livello AI).
type AIProposalInput struct {
	Question   string
	Value      any // nil = nessuna fonte
	Sources    []AISource
	Reason     string
	Confidence string
}

// AIProposal è una proposta in attesa.
type AIProposal struct {
	ID         string     `json:"id"`
	Question   string     `json:"question"`
	Value      any        `json:"value"`
	Sources    []AISource `json:"sources"`
	Reason     string     `json:"reason"`
	Confidence string     `json:"confidence"`
	CreatedAt  time.Time  `json:"created_at"`
}

func aiProposals(ctx context.Context, tx pgx.Tx, reviewID, memberID string) ([]AIProposal, error) {
	out := []AIProposal{}
	if memberID == "" {
		return out, nil
	}
	rows, err := reviewsql.New(tx).PendingAIProposals(ctx, reviewsql.PendingAIProposalsParams{ReviewID: reviewID, CreatedBy: memberID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		x := AIProposal{ID: r.ID, Question: r.QuestionKey, Sources: []AISource{}, Reason: r.Reason, Confidence: r.Confidence, CreatedAt: r.CreatedAt}
		if len(r.Value) > 0 {
			if err := json.Unmarshal(r.Value, &x.Value); err != nil {
				return nil, err
			}
		}
		if len(r.Sources) > 0 {
			if err := json.Unmarshal(r.Sources, &x.Sources); err != nil {
				return nil, err
			}
		}
		out = append(out, x)
	}
	return out, nil
}

// SaveAIProposals conserva le proposte di una sezione: sostituiscono quelle ancora in attesa
// della stessa persona sulle stesse domande. Una domanda che nel frattempo ha una risposta, o
// che la persona non può più compilare, si salta; un valore che non vale per la domanda diventa
// «nessuna fonte» (Regia non salva mai un valore che la domanda non accetta).
func (s *Service) SaveAIProposals(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in []AIProposalInput) (*View, error) {
	if actor.MemberID == "" {
		return nil, engine.ErrForbidden
	}
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return nil, err
	}
	qs := reviewsql.New(tx)
	for _, pi := range in {
		q, sec := def.question(pi.Question)
		if q == nil || q.Type == QAttachment || !p.canAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
			continue
		}
		if a, ok := r.Answers[q.Key]; ok && q.complete(a.V) {
			continue
		}
		val := pi.Value
		if val != nil {
			if nv, err := q.NormalizeValue(val); err != nil || nv == nil {
				val = nil
			} else {
				val = nv
			}
		}
		conf, sources := pi.Confidence, pi.Sources
		if val == nil {
			conf, sources = ConfNone, []AISource{}
		}
		switch conf {
		case ConfHigh, ConfMid, ConfLow, ConfNone:
		default:
			conf = ConfLow
		}
		if sources == nil {
			sources = []AISource{}
		}
		var raw []byte
		if val != nil {
			raw, _ = json.Marshal(val)
		}
		srcRaw, _ := json.Marshal(sources)
		if err := qs.SupersedeAIProposal(ctx, reviewsql.SupersedeAIProposalParams{ReviewID: r.ID, CreatedBy: actor.MemberID, QuestionKey: q.Key}); err != nil {
			return nil, err
		}
		if err := qs.InsertAIProposal(ctx, reviewsql.InsertAIProposalParams{ReviewID: r.ID, QuestionKey: q.Key, Value: raw, Sources: srcRaw,
			Reason: clip.Ellipsis(pi.Reason, 1000), Confidence: conf, CreatedBy: actor.MemberID}); err != nil {
			return nil, err
		}
	}
	return s.View(ctx, tx, actor, el.ID)
}

// AIDecision è la decisione su una proposta: Accept con il valore della proposta o, se Value
// c'è, con il valore cambiato dalla persona.
type AIDecision struct {
	ID     string `json:"id"`
	Accept bool   `json:"accept"`
	Value  any    `json:"value,omitempty"`
}

// AIDecided riassume le decisioni, per il registro delle chiamate.
type AIDecided struct {
	Accepted   int      `json:"accepted"`
	Edited     int      `json:"edited"`
	Discarded  int      `json:"discarded"`
	ElementIDs []string `json:"-"`
}

// DecideAIProposals applica le decisioni della persona. Accettare è rispondere: valgono i
// permessi sulla sezione e il controllo del valore; la risposta porta la sorgente «ai».
func (s *Service) DecideAIProposals(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, ds []AIDecision) (*View, *AIDecided, error) {
	if actor.MemberID == "" {
		return nil, nil, engine.ErrForbidden
	}
	if len(ds) == 0 || len(ds) > 200 {
		return nil, nil, engine.InvalidCode("validation.reviews.ai_decisions_count", "decisions", "da 1 a 200 decisioni per volta")
	}
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, nil, err
	}
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return nil, nil, err
	}
	res := &AIDecided{ElementIDs: []string{r.ID}}
	vals := map[string]any{}
	origin := map[string]*AnswerAI{}
	for _, d := range ds {
		if err := s.decideOneAIProposal(ctx, tx, actor, r, def, p, d, res, vals, origin); err != nil {
			return nil, nil, err
		}
	}
	if err := s.writeDecidedAI(ctx, tx, actor, el, r, def, vals, origin); err != nil {
		return nil, nil, err
	}
	v, err := s.View(ctx, tx, actor, el.ID)
	return v, res, err
}

// decideOneAIProposal applica la decisione su una proposta: scartarla, oppure accettarla (anche cambiata) controllando permessi e valore.
func (s *Service) decideOneAIProposal(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, def *Definition, p *perms, d AIDecision, res *AIDecided, vals map[string]any, origin map[string]*AnswerAI) error {
	qs := reviewsql.New(tx)
	locked, err := qs.LockAIProposal(ctx, reviewsql.LockAIProposalParams{ReviewID: r.ID, CreatedBy: actor.MemberID, ID: d.ID})
	qkey, raw := locked.QuestionKey, locked.Value
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.InvalidCode("validation.reviews.ai_proposal_gone", "decisions", "la proposta non c'è più: la domanda ha già una risposta o è stata riproposta")
	}
	if err != nil {
		return err
	}
	if !d.Accept {
		if err := qs.DiscardAIProposal(ctx, d.ID); err != nil {
			return err
		}
		res.Discarded++
		return nil
	}
	q, sec := def.question(qkey)
	if q == nil {
		return engine.InvalidCode("validation.reviews.question_unknown", "decisions", "domanda inesistente in questo modello")
	}
	if !p.canAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
		if r.Stage == StageCompile || r.Stage == StageClarification || r.Stage == StageExam {
			return engine.ErrForbidden
		}
		return engine.InvalidCode("validation.reviews.not_fillable", "decisions", "la valutazione non si compila in questa fase")
	}
	if !p.ownAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.answer", false, "", false); err != nil {
			return err
		}
	}
	nv, edited, err := aiProposalValue(q, raw, d)
	if err != nil {
		return err
	}
	status := "accepted"
	if edited {
		status = "edited"
		res.Edited++
	} else {
		res.Accepted++
	}
	if err := qs.SetAIProposalStatus(ctx, reviewsql.SetAIProposalStatusParams{ID: d.ID, Status: status}); err != nil {
		return err
	}
	vals[q.Key] = nv
	origin[q.Key] = &AnswerAI{Proposal: d.ID, Edited: edited}
	return nil
}

// aiProposalValue sceglie il valore da scrivere (quello corretto da chi decide, altrimenti quello proposto), lo normalizza e dice se è stato modificato rispetto alla proposta.
func aiProposalValue(q *Question, raw []byte, d AIDecision) (nv any, edited bool, err error) {
	var proposed any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &proposed); err != nil {
			return nil, false, err
		}
	}
	v := proposed
	if d.Value != nil {
		v = d.Value
	}
	if v == nil {
		return nil, false, engine.InvalidCode("validation.reviews.ai_proposal_empty", "decisions", "la proposta non ha un valore: rispondi a mano")
	}
	nv, err = q.NormalizeValue(v)
	if err != nil {
		return nil, false, err
	}
	if nv == nil {
		return nil, false, engine.InvalidCode("validation.reviews.ai_proposal_empty", "decisions", "la proposta non ha un valore: rispondi a mano")
	}
	if proposed != nil {
		pn, _ := q.NormalizeValue(proposed)
		edited = !jsonEqual(pn, nv)
	} else {
		edited = true
	}
	return nv, edited, nil
}

// writeDecidedAI scrive le risposte accettate con sorgente «ai» e avvia la compilazione, o aggiorna l'elemento se era già avviata.
func (s *Service) writeDecidedAI(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, r *reviewRow, def *Definition, vals map[string]any, origin map[string]*AnswerAI) error {
	qs := reviewsql.New(tx)
	if len(vals) > 0 {
		facts, err := s.contextFacts(ctx, tx, r)
		if err != nil {
			return err
		}
		if err := s.writeAnswersFrom(ctx, tx, actor, r, def, facts, vals, "ai", origin); err != nil {
			return err
		}
		if r.ElementStateCat == "todo" && r.Stage == StageCompile {
			if err := s.startCompiling(ctx, tx, actor, el); err != nil {
				return err
			}
		} else if err := qs.TouchElement(ctx, reviewsql.TouchElementParams{ID: el.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
	}
	return nil
}
