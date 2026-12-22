package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/sqlval"
)

// Fonti per «Precompila il questionario» (funzione AI «questionnaires», docs/development/ai.md). Il
// modulo raccoglie, con i permessi di chi compila, ciò che il modello può citare:
//   - le risposte confermate (valutazioni concluse con un esito) della stessa applicazione e, per
//     le domande che lì non hanno risposta, delle applicazioni simili (stessa classificazione dei
//     dati e stessa criticità, prima quelle con lo stesso hosting);
//   - i fatti dell'oggetto valutato e dell'applicazione (classe, dati trattati, dipendenze,
//     servizi in pipeline, vulnerabilità…).
// Pagine Knowledge e allegati li legge il livello AI (internal/ai/questionnaire.go). Il modulo
// non chiama mai il modello: AIContext è una lettura.

// Limiti delle fonti.
const (
	aiMaxQuestions   = 40 // domande per chiamata (le altre alla prossima)
	aiMaxPastReviews = 40 // valutazioni passate lette
	aiMaxPerQuestion = 3  // risposte passate per domanda
	aiMaxSimilarApps = 8
	aiMaxFacts       = 60
)

// AIQuestion è una domanda da proporre, con la definizione (per controllare il valore).
type AIQuestion struct {
	Question
	// Highlights: score | rules (vedi Definition.Highlights).
	Highlights []string
	// PrefillValue: il valore che il fatto di `prefill` darebbe (nil = nessuno).
	PrefillValue any
}

// AIPastAnswer è una risposta confermata di un'altra valutazione, già valida per la domanda.
type AIPastAnswer struct {
	Question       string // domanda di questa valutazione
	SourceQuestion string // domanda nella valutazione passata (per il link)
	ReviewKey      string
	ReviewTitle    string
	ReviewID       string
	AppKey         string
	AppTitle       string
	// Similar: vuoto per la stessa applicazione, altrimenti perché l'applicazione è simile.
	Similar   string
	Value     any
	Outcome   string
	DecidedAt time.Time
}

// AIFact è un fatto del grafo, con l'elemento da cui viene.
type AIFact struct {
	Key, Name string
	Values    []any
	RefKey    string
	RefTitle  string
}

// AIContext è ciò che serve per proporre le risposte di una sezione.
type AIContext struct {
	ReviewID, ReviewKey, ReviewTitle string
	TypeName, TemplateName           string
	SectionKey, SectionTitle         string
	Request                          Ref
	Impact                           *Ref
	App                              *Ref
	Questions                        []AIQuestion
	// Remaining: domande proponibili oltre il limite di una chiamata.
	Remaining  int
	Past       []AIPastAnswer
	Facts      []AIFact
	ElementIDs []string
}

func normLabel(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

// AIContext raccoglie le domande ancora senza risposta della sezione e le fonti che la persona
// può leggere. Serve poter compilare la sezione adesso.
func (s *Service) AIContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, section string) (*AIContext, error) {
	if actor.MemberID == "" {
		return nil, engine.ErrForbidden
	}
	_, r, err := s.resolve(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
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
		return nil, engine.InvalidCode("validation.reviews.section_unknown", "section", "sezione inesistente in questo modello")
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	if !p.canAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
		if r.Stage == StageCompile || r.Stage == StageClarification || r.Stage == StageExam {
			return nil, engine.ErrForbidden
		}
		return nil, engine.InvalidCode("validation.reviews.not_fillable", "section", "la valutazione non si compila in questa fase")
	}
	facts, err := s.contextFacts(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	answers := r.answerValues()
	ev := Evaluate(def, facts, answers)
	if st, ok := ev.Sections[sec.Key]; !ok || !st.Visible {
		return nil, engine.InvalidCode("validation.reviews.section_hidden", "section", "la sezione non si vede con le risposte date")
	}
	out := &AIContext{ReviewID: r.ID, ReviewKey: r.Key, ReviewTitle: r.Title, TypeName: r.TypeName, TemplateName: def.Name,
		SectionKey: sec.Key, SectionTitle: sec.Title, ElementIDs: []string{r.ID, r.RequestID}}
	fillAIQuestions(out, def, sec, ev, answers, facts)
	qs := reviewsql.New(tx)
	appID, err := s.aiReviewedObjects(ctx, tx, actor, qs, r, out)
	if err != nil {
		return nil, err
	}
	if len(out.Questions) == 0 {
		return out, nil
	}

	// Fatti: dell'oggetto valutato (come li vedono le condizioni) e dell'applicazione.
	if err := s.aiFacts(ctx, tx, actor, out, facts, appID, r.OnProject); err != nil {
		return nil, err
	}

	// Risposte confermate: stessa applicazione, poi applicazioni simili per le domande scoperte.
	if appID == "" {
		return out, nil
	}
	if err := s.aiPastAnswers(ctx, tx, actor, qs, r, out, appID); err != nil {
		return nil, err
	}
	return out, nil
}

// fillAIQuestions elenca le domande visibili della sezione ancora senza risposta (fino al limite di una chiamata) con i suggerimenti e i valori precompilati.
func fillAIQuestions(out *AIContext, def *Definition, sec *Section, ev *Evaluation, answers map[string]any, facts engine.Facts) {
	hl := def.Highlights()
	for _, q := range sec.Questions {
		if !ev.Visible[q.Key] || q.Type == QAttachment {
			continue
		}
		if v, ok := answers[q.Key]; ok && q.complete(v) {
			continue
		}
		if len(out.Questions) == aiMaxQuestions {
			out.Remaining++
			continue
		}
		aq := AIQuestion{Question: q, Highlights: hl[q.Key]}
		if q.Prefill != "" {
			aq.PrefillValue = q.prefill(facts[strings.ToLower(q.Prefill)])
		}
		out.Questions = append(out.Questions, aq)
	}
}

// aiReviewedObjects aggiunge al contesto l'oggetto valutato, l'impatto e l'applicazione (se la persona la può leggere) e restituisce l'id dell'applicazione.
func (s *Service) aiReviewedObjects(ctx context.Context, tx pgx.Tx, actor engine.Actor, qs *reviewsql.Queries, r *reviewRow, out *AIContext) (string, error) {
	reviewed, err := qs.ReviewedElementRef(ctx, r.RequestID)
	if err != nil {
		return "", err
	}
	out.Request = Ref{ID: reviewed.ID, Key: reviewed.Key, Title: reviewed.Title}
	var appID string
	if r.ImpactID != nil {
		// Impatto o work package (che può non avere un'applicazione).
		x, err := qs.ImpactAndApplicationRef(ctx, *r.ImpactID)
		if err != nil {
			return "", err
		}
		imp := Ref{ID: x.ID, Key: x.Key, Title: x.Title}
		out.Impact = &imp
		out.ElementIDs = append(out.ElementIDs, imp.ID)
		app := Ref{ID: sqlval.Deref(x.ApplicationID), Key: sqlval.Deref(x.ApplicationKey), Title: sqlval.Deref(x.ApplicationTitle)}
		if x.ApplicationID == nil {
			// Nessuna applicazione: niente da aggiungere.
		} else if ok, err := s.eng.CanRead(ctx, tx, actor, app.ID); err != nil {
			return "", err
		} else if ok {
			out.App, appID = &app, app.ID
			out.ElementIDs = append(out.ElementIDs, app.ID)
		}
	}
	return appID, nil
}

// aiPastAnswers aggiunge le risposte confermate delle valutazioni concluse sulla stessa applicazione e, per le domande ancora scoperte, su applicazioni simili.
func (s *Service) aiPastAnswers(ctx context.Context, tx pgx.Tx, actor engine.Actor, qs *reviewsql.Queries, r *reviewRow, out *AIContext, appID string) error {
	tplKey, err := qs.TemplateKeyOf(ctx, r.TemplateID)
	if err != nil {
		return err
	}
	found, err := s.aiPast(ctx, tx, actor, out, []string{appID}, map[string]string{appID: ""}, r.ID, tplKey, nil)
	if err != nil {
		return err
	}
	var missing []string
	for _, q := range out.Questions {
		if found[q.Key] == 0 {
			missing = append(missing, q.Key)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	similar, err := s.similarApps(ctx, tx, actor, appID)
	if err != nil || len(similar) == 0 {
		return err
	}
	ids := make([]string, 0, len(similar))
	for id := range similar {
		ids = append(ids, id)
	}
	if _, err := s.aiPast(ctx, tx, actor, out, ids, similar, r.ID, tplKey, missing); err != nil {
		return err
	}
	return nil
}

// aiFacts aggiunge i fatti con un nome (quelli che l'editor dei processi descrive), senza i
// fatti di base e senza i ruoli (sono persone, non servono a rispondere).
func (s *Service) aiFacts(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *AIContext, facts engine.Facts, appID string, onProject bool) error {
	// I nomi dei fatti sono configurazione (il catalogo dell'editor dei processi, riservato a chi
	// amministra i processi): si leggono con un attore di servizio e se ne usano solo chiave e
	// nome. I valori vengono dagli elementi che la persona può leggere.
	catalog := engine.Actor{MemberID: actor.MemberID, Permissions: []string{engine.PermProcessAdmin, "element.read"}}
	add := func(typeKey string, f engine.Facts, ref Ref, prefix string) error {
		infos, err := s.eng.FactsOfType(ctx, tx, catalog, typeKey)
		if err != nil {
			return err
		}
		for _, fi := range infos {
			if len(out.Facts) >= aiMaxFacts {
				return nil
			}
			switch fi.Key {
			case "type", "state", "phase", "category", "space":
				continue
			}
			if strings.HasPrefix(fi.Key, "role.") || fi.Source == "ruolo" {
				continue
			}
			vals := f[prefix+fi.Key]
			if len(vals) == 0 {
				continue
			}
			out.Facts = append(out.Facts, AIFact{Key: prefix + fi.Key, Name: fi.Name, Values: vals, RefKey: ref.Key, RefTitle: ref.Title})
		}
		return nil
	}
	// Prima i fatti dell'applicazione: rispondono alle domande sull'applicazione (hosting, dati,
	// criticità) e non devono restare fuori dal tetto perché la richiesta ha molti fatti suoi.
	if appID != "" {
		if app, err := s.eng.Get(ctx, tx, actor, appID); err == nil { // non si legge più: niente fatti suoi
			af, err := s.eng.ElementFacts(ctx, tx, app)
			if err != nil {
				return err
			}
			if err := add(app.TypeKey, af, *out.App, ""); err != nil {
				return err
			}
		}
	}
	rootType, subType, prefix := RequestType, ImpactType, "richiesta."
	if onProject {
		rootType, subType, prefix = ProjectType, WorkPackageType, "progetto."
	}
	if out.Impact != nil {
		if err := add(subType, facts, *out.Impact, ""); err != nil {
			return err
		}
		return add(rootType, facts, out.Request, prefix)
	}
	return add(rootType, facts, out.Request, "")
}

// similarApps sono le applicazioni con la stessa classificazione dei dati e la stessa criticità
// (prima quelle con lo stesso hosting) che la persona può leggere: id → motivo.
func (s *Service) similarApps(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID string) (map[string]string, error) {
	qs := reviewsql.New(tx)
	profile, err := qs.ApplicationProfile(ctx, appID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if profile.DataClassification == nil || profile.Criticality == nil {
		return nil, nil
	}
	cs, err := qs.SimilarApplications(ctx, reviewsql.SimilarApplicationsParams{Hosting: profile.Hosting, ApplicationID: appID,
		DataClassification: *profile.DataClassification, Criticality: *profile.Criticality})
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, c := range cs {
		if len(out) == aiMaxSimilarApps {
			break
		}
		ok, err := s.eng.CanRead(ctx, tx, actor, c.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		why := "stessa classificazione dei dati e stessa criticità"
		if c.SameHosting {
			why += ", stesso hosting"
		}
		out[c.ID] = why
	}
	return out, nil
}

// aiPast aggiunge le risposte confermate delle valutazioni concluse sulle applicazioni date
// (only: solo queste domande, nil = tutte). Restituisce quante risposte per domanda.
func (s *Service) aiPast(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *AIContext, apps []string, why map[string]string,
	self, tplKey string, only []string) (map[string]int, error) {
	list, err := reviewsql.New(tx).PastReviewsOfApplications(ctx, reviewsql.PastReviewsOfApplicationsParams{Applications: apps, Self: self, MaxRows: aiMaxPastReviews})
	if err != nil {
		return nil, err
	}
	count := map[string]int{}
	for _, q := range out.Questions {
		for _, pa := range out.Past {
			if pa.Question == q.Key {
				count[q.Key]++
			}
		}
	}
	defs := map[string]*Definition{}
	want := func(k string) bool {
		if only == nil {
			return true
		}
		for _, o := range only {
			if o == k {
				return true
			}
		}
		return false
	}
	for _, pr := range list {
		ok, err := s.eng.CanRead(ctx, tx, actor, pr.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		def := defs[pr.TemplateID]
		if def == nil {
			if def, _, err = loadTemplateVersion(ctx, tx, pr.TemplateID); err != nil {
				return nil, err
			}
			defs[pr.TemplateID] = def
		}
		if err := aiPastFromReview(out, pr, def, count, want, why, tplKey); err != nil {
			return nil, err
		}
	}
	return count, nil
}

// aiPastFromReview aggiunge al contesto le risposte di una valutazione passata alle domande che la persona sta compilando, cercando la domanda per chiave (stesso modello) o per etichetta e tipo.
func aiPastFromReview(out *AIContext, pr reviewsql.PastReviewsOfApplicationsRow, def *Definition, count map[string]int, want func(string) bool, why map[string]string, tplKey string) error {
	stored := map[string]storedAnswer{}
	if len(pr.Answers) > 0 {
		if err := json.Unmarshal(pr.Answers, &stored); err != nil {
			return err
		}
	}
	for _, q := range out.Questions {
		if !want(q.Key) || count[q.Key] >= aiMaxPerQuestion {
			continue
		}
		src := pastSourceQuestion(def, q, pr.TemplateKey == tplKey)
		a, has := stored[src]
		if src == "" || !has || a.V == nil {
			continue
		}
		nv, err := q.NormalizeValue(a.V)
		if err != nil || nv == nil {
			continue // la risposta passata non vale per questa domanda (opzioni diverse)
		}
		count[q.Key]++
		out.Past = append(out.Past, AIPastAnswer{Question: q.Key, SourceQuestion: src, ReviewID: pr.ID, ReviewKey: pr.Key, ReviewTitle: pr.Title,
			AppKey: sqlval.Deref(pr.ApplicationKey), AppTitle: pr.ApplicationTitle, Similar: why[pr.ApplicationID], Value: nv, Outcome: pr.Outcome, DecidedAt: timeOf(pr.DecidedAt)})
		if !containsStr(out.ElementIDs, pr.ID) {
			out.ElementIDs = append(out.ElementIDs, pr.ID)
		}
	}
	return nil
}

// pastSourceQuestion cerca nel modello passato la domanda che corrisponde a q: la stessa chiave (se è lo stesso modello) o la stessa etichetta dello stesso tipo.
func pastSourceQuestion(def *Definition, q AIQuestion, sameTemplate bool) string {
	if sameTemplate {
		if pq, _ := def.question(q.Key); pq != nil && pq.Type == q.Type {
			return q.Key
		}
	}
	src := ""
	for _, sc := range def.Sections {
		for _, pq := range sc.Questions {
			if src == "" && pq.Type == q.Type && normLabel(pq.Label) == normLabel(q.Label) {
				src = pq.Key
			}
		}
	}
	return src
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
