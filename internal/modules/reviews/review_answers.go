package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Risposte

// writeAnswers salva le risposte (già normalizzate) con la storia, aggiorna il riepilogo
// della valutazione e le prescrizioni proposte dalle regole di derivazione.
func (s *Service) writeAnswers(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, def *Definition, facts engine.Facts, vals map[string]any, source string) error {
	return s.writeAnswersFrom(ctx, tx, actor, r, def, facts, vals, source, nil)
}

// writeAnswersFrom è writeAnswers con l'origine delle risposte accettate da una proposta dell'AI
// (source "ai"): resta nella storia (ai_proposal_id, ai_edited) e nella risposta corrente.
func (s *Service) writeAnswersFrom(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, def *Definition, facts engine.Facts, vals map[string]any, source string, origin map[string]*AnswerAI) error {
	q := reviewsql.New(tx)
	changed, err := storeAnswers(ctx, q, actor, r, vals, source, origin)
	if err != nil {
		return err
	}
	ev := Evaluate(def, facts, r.answerValues())
	answers, _ := json.Marshal(r.Answers)
	if err := q.UpdateReviewAnswers(ctx, reviewsql.UpdateReviewAnswersParams{ElementID: r.ID, Answers: answers,
		RequiredTotal: int32(ev.Required), RequiredMissing: int32(len(def.missingOf(ev, false)))}); err != nil {
		return err
	}
	if err := syncDerived(ctx, tx, actor, r.ID, ev.Derived); err != nil {
		return err
	}
	if err := syncDerivedRequirements(ctx, tx, r.ID, ev.DerivedRequirements); err != nil {
		return err
	}
	if err := syncDerivedCatalog(ctx, tx, r.ID, ev.DerivedCatalog); err != nil {
		return err
	}
	return s.afterAnswersChanged(ctx, tx, actor, r, def, q, changed, source)
}

// storeAnswers scrive le risposte cambiate (anche sull'oggetto in memoria) e restituisce quelle che sono davvero cambiate.
func storeAnswers(ctx context.Context, q *reviewsql.Queries, actor engine.Actor, r *reviewRow, vals map[string]any, source string, origin map[string]*AnswerAI) (map[string]any, error) {
	now := time.Now().UTC()
	changed := map[string]any{}
	for k, v := range vals {
		cur, had := r.Answers[k]
		if had && jsonEqual(cur.V, v) && !(cur.Src == "prefill" && source != "prefill") && source != "ai" {
			continue // nessun cambiamento (una conferma di una precompilazione invece conta)
		}
		if !had && v == nil {
			continue
		}
		raw, _ := json.Marshal(v)
		if v == nil {
			raw = nil
		}
		var propID *string
		edited := false
		if o := origin[k]; o != nil {
			propID, edited = &o.Proposal, o.Edited
		}
		if err := q.InsertAnswer(ctx, reviewsql.InsertAnswerParams{ReviewID: r.ID, QuestionKey: k, Value: raw, Source: source,
			AnsweredBy: sqlval.OptionalString(actor.MemberID), AiProposalID: propID, AiEdited: edited}); err != nil {
			return nil, err
		}
		if v == nil {
			delete(r.Answers, k)
		} else {
			var by *string
			if actor.MemberID != "" {
				by = &actor.MemberID
			}
			r.Answers[k] = storedAnswer{V: v, By: by, At: now, Src: source, AI: origin[k]}
		}
		changed[k] = v
	}
	return changed, nil
}

// afterAnswersChanged porta nel dossier le risposte nuove, le scrive nella storia e toglie le proposte dell'AI sulle domande che hanno ora una risposta.
func (s *Service) afterAnswersChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, def *Definition, q *reviewsql.Queries, changed map[string]any, source string) error {
	if len(changed) > 0 && source != "prefill" {
		// Il dato del dossier ancora vuoto prende la risposta (mai al posto di un dato dichiarato).
		if err := s.dossierWrite(ctx, tx, actor, r, def, changed); err != nil {
			return err
		}
	}
	if len(changed) > 0 && source != "prefill" {
		keys := make([]string, 0, len(changed))
		for k := range changed {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		payload := struct {
			Questions []string `json:"questions"`
			AI        bool     `json:"ai,omitempty"`
		}{keys, source == "ai"}
		if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "answers", "", payload, nil); err != nil {
			return err
		}
	}
	// Una domanda che riceve una risposta non ha più proposte dell'AI in attesa (di nessuno).
	if len(changed) > 0 {
		keys := make([]string, 0, len(changed))
		for k := range changed {
			keys = append(keys, k)
		}
		if err := q.SupersedeAIProposalsOfQuestions(ctx, reviewsql.SupersedeAIProposalsOfQuestionsParams{ReviewID: r.ID, Questions: keys}); err != nil {
			return err
		}
	}
	return nil
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// syncDerived allinea le prescrizioni proposte dalle regole alle risposte: le nuove si
// aggiungono, quelle non più proposte si tolgono finché il team non le ha confermate o scartate.
func syncDerived(ctx context.Context, tx pgx.Tx, actor engine.Actor, reviewID string, derived []Derivation) error {
	q := reviewsql.New(tx)
	keys := make([]string, 0, len(derived))
	for _, d := range derived {
		keys = append(keys, d.Key)
		if err := q.InsertRulePrescription(ctx, reviewsql.InsertRulePrescriptionParams{ID: db.NewID(), ReviewID: reviewID, RuleKey: d.Key,
			Text: strings.TrimSpace(d.Text), Category: d.Category, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
	}
	return q.DeleteStaleRulePrescriptions(ctx, reviewsql.DeleteStaleRulePrescriptionsParams{ReviewID: reviewID, Keys: keys})
}

// syncDerivedRequirements allinea i «requisiti proposti» alle risposte: i nuovi si aggiungono,
// quelli non più derivati si tolgono se non sono ancora diventati requisiti. Una regola che in
// una versione precedente aveva già prodotto una prescrizione decisa (accettata o scartata)
// non propone anche il requisito: la prescrizione già creata resta com'è.
func syncDerivedRequirements(ctx context.Context, tx pgx.Tx, reviewID string, derived []Derivation) error {
	q := reviewsql.New(tx)
	keys := make([]string, 0, len(derived))
	for _, d := range derived {
		keys = append(keys, d.Key)
		if err := q.UpsertRequirementProposal(ctx, reviewsql.UpsertRequirementProposalParams{ReviewID: reviewID, RuleKey: d.Key,
			Title: strings.TrimSpace(d.Title), Text: strings.TrimSpace(d.Text), Category: d.Category, Method: d.Method,
			CheckKey: sqlval.OptionalString(strings.TrimSpace(d.Check))}); err != nil {
			return err
		}
	}
	return q.DeleteStaleRequirementProposals(ctx, reviewsql.DeleteStaleRequirementProposalsParams{ReviewID: reviewID, Keys: keys})
}

// syncDerivedCatalog allinea le voci di catalogo accese dalle risposte (derivazioni di tipo
// «catalog»): durante la compilazione restano proposte della valutazione, alla conclusione il
// modulo dei requisiti le trasforma in requisiti con origine catalogo.
func syncDerivedCatalog(ctx context.Context, tx pgx.Tx, reviewID string, derived []Derivation) error {
	q := reviewsql.New(tx)
	keys := make([]string, 0, len(derived))
	for _, d := range derived {
		keys = append(keys, d.Key)
		if err := q.UpsertCatalogProposal(ctx, reviewsql.UpsertCatalogProposalParams{ReviewID: reviewID, RuleKey: d.Key, CatalogKey: d.Catalog,
			Baselines: nonNil(d.Baselines), Items: nonNil(d.Items)}); err != nil {
			return err
		}
	}
	return q.DeleteStaleCatalogProposals(ctx, reviewsql.DeleteStaleCatalogProposalsParams{ReviewID: reviewID, Keys: keys})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// SaveAnswers salva in parte le risposte (salvataggio automatico): valori nil cancellano.
// Il primo salvataggio porta la valutazione da "da compilare" alla fase di compilazione.
func (s *Service) SaveAnswers(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in map[string]any) (*View, error) {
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
	vals, byAdmin, err := s.normalizeAnswers(ctx, tx, p, r, def, in)
	if err != nil {
		return nil, err
	}
	facts, err := s.contextFacts(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	if byAdmin {
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.answer", false, "", false); err != nil {
			return nil, err
		}
	}
	if err := s.writeAnswers(ctx, tx, actor, r, def, facts, vals, "manual"); err != nil {
		return nil, err
	}
	if r.ElementStateCat == "todo" && r.Stage == StageCompile {
		if err := s.startCompiling(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	} else if err := reviewsql.New(tx).TouchElement(ctx, reviewsql.TouchElementParams{ID: el.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// normalizeAnswers controlla che ogni risposta sia di una domanda del modello, che la persona la possa dare in questa fase e che il valore valga; dice se serve la registrazione d'ufficio.
func (s *Service) normalizeAnswers(ctx context.Context, tx pgx.Tx, p *perms, r *reviewRow, def *Definition, in map[string]any) (map[string]any, bool, error) {
	if len(in) > 500 {
		return nil, false, engine.InvalidCode("validation.reviews.answers_too_many", "answers", "troppe risposte in un salvataggio")
	}
	vals := map[string]any{}
	byAdmin := false
	for k, v := range in {
		q, sec := def.question(k)
		if q == nil {
			return nil, false, engine.InvalidCode("validation.reviews.question_unknown", "answers."+k, "domanda inesistente in questo modello")
		}
		if !p.ownAnswer(r.Stage, sec.Key, sec.FilledBy == "team") && p.canAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
			byAdmin = true
		}
		if !p.canAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
			if r.Stage == StageCompile || r.Stage == StageClarification || r.Stage == StageExam {
				return nil, false, engine.ErrForbidden
			}
			return nil, false, engine.InvalidCode("validation.reviews.not_fillable", "answers", "la valutazione non si compila in questa fase")
		}
		nv, err := q.NormalizeValue(v)
		if err != nil {
			return nil, false, err
		}
		if q.Type == QAttachment && nv != nil {
			ids := nv.([]string)
			n, err := reviewsql.New(tx).UploadedAttachmentCount(ctx, reviewsql.UploadedAttachmentCountParams{ElementID: r.ID, Ids: ids})
			if err != nil {
				return nil, false, err
			}
			if int(n) != len(ids) {
				return nil, false, engine.InvalidCode("validation.reviews.attachment_not_uploaded", "answers."+k, "allegato non caricato su questa valutazione")
			}
		}
		vals[k] = nv
	}
	return vals, byAdmin, nil
}

// startCompiling porta la valutazione nella prima fase "in corso" raggiungibile, come
// farebbe "Inizia la compilazione".
func (s *Service) startCompiling(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) error {
	phases, _, err := s.eng.Phases(ctx, tx, el)
	if err != nil {
		return err
	}
	for _, ph := range phases {
		if ph.Category != "in_progress" || ph.OffPath {
			continue
		}
		_, err := s.eng.Transition(ctx, tx, actor, el.ID, ph.Name, "", engine.TransitionOpts{System: true})
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			continue // passaggio non previsto da questa fase: si prova la successiva
		}
		return err
	}
	return nil
}

// AnswerHistory è una voce della storia delle risposte.
type AnswerHistory struct {
	ID       int64  `json:"id"`
	Question string `json:"question"`
	Value    any    `json:"value"`
	Source   string `json:"source"`
	// AIEdited: per source "ai", la proposta è stata cambiata prima di accettarla.
	AIEdited bool      `json:"ai_edited,omitempty"`
	By       *string   `json:"by"`
	At       time.Time `json:"at"`
}

// History restituisce la storia delle risposte (tutte o di una domanda), dalla più recente.
func (s *Service) History(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, question string) ([]AnswerHistory, error) {
	_, r, err := s.resolve(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	rows, err := reviewsql.New(tx).AnswerHistory(ctx, reviewsql.AnswerHistoryParams{ReviewID: r.ID, Question: question})
	if err != nil {
		return nil, err
	}
	out := make([]AnswerHistory, 0, len(rows))
	for _, x := range rows {
		h := AnswerHistory{ID: x.ID, Question: x.QuestionKey, Source: x.Source, AIEdited: x.AiEdited, By: x.AnsweredByName, At: x.AnsweredAt}
		if len(x.Value) > 0 {
			if err := json.Unmarshal(x.Value, &h.Value); err != nil {
				return nil, err
			}
		}
		out = append(out, h)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Sezioni assegnate

// Assign assegna una sezione a una persona (memberID vuoto = toglie l'assegnazione). Lo
// fanno chi avvia il questionario e il team.
func (s *Service) Assign(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, section, memberID string) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	if !(p.owner || p.team || p.admin) {
		return nil, engine.ErrForbidden
	}
	if r.Stage == StageConcluded || r.Stage == StageCancelled {
		return nil, engine.InvalidCode("validation.reviews.closed", "section", "la valutazione è chiusa")
	}
	if !(p.owner || p.team) {
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.assign", false, "", false); err != nil {
			return nil, err
		}
	}
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return nil, err
	}
	var sec *Section
	for i := range def.Sections {
		if def.Sections[i].Key == section {
			sec = &def.Sections[i]
		}
	}
	if sec == nil {
		return nil, engine.NotFound("section", "", "sezione inesistente")
	}
	same, err := s.changeSectionAssignee(ctx, tx, actor, p, r, sec, memberID)
	if err != nil {
		return nil, err
	}
	if same {
		return s.View(ctx, tx, actor, el.ID)
	}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "assignment", section, struct {
		MemberID string `json:"member_id"`
	}{memberID}, nil); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// changeSectionAssignee toglie o dà la sezione a un membro (il compilatore ottiene il ruolo e l'avviso); same dice che la sezione era già sua e non c'è niente da fare.
func (s *Service) changeSectionAssignee(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *perms, r *reviewRow, sec *Section, memberID string) (same bool, err error) {
	section := sec.Key
	if memberID == "" {
		if err := reviewsql.New(tx).DeleteSectionAssignment(ctx, reviewsql.DeleteSectionAssignmentParams{ReviewID: r.ID, SectionKey: section}); err != nil {
			return false, err
		}
		return false, nil
	}
	_, err = reviewsql.New(tx).ActiveMemberName(ctx, memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, engine.InvalidCode("validation.member_not_found", "member_id", "membro inesistente o non attivo")
	}
	if err != nil {
		return false, err
	}
	if p.assignments[sec.Key] == memberID {
		return true, nil
	}
	if err := reviewsql.New(tx).UpsertSectionAssignment(ctx, reviewsql.UpsertSectionAssignmentParams{ReviewID: r.ID, SectionKey: sec.Key,
		MemberID: memberID, AssignedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return false, err
	}
	// Il compilatore vede la valutazione (ruolo sull'elemento) e riceve l'avviso.
	if err := setRole(ctx, tx, actor, r.ID, RoleCompiler, memberID, ""); err != nil {
		return false, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: r.ID, ActorID: actor.MemberID,
		Members: []string{memberID}}, sectionNotice{Event: "section", Section: sec.Title, Team: r.Team}); err != nil {
		return false, err
	}
	return false, nil
}
