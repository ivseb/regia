package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/sqlval"
)

// Campi di uscita: alla conclusione di una valutazione l'esito (o il punteggio, o una risposta)
// si scrive da solo in un campo della richiesta, del progetto o del work package, e fa scattare
// le regole «review:<tipo>» del processo. Così nessuno copia a mano l'esito di una valutazione
// «Dimensione» nel campo dimensione del progetto.

// OutputField è una voce dei campi di uscita di un tipo di valutazione.
type OutputField struct {
	// Source: outcome (la chiave dell'esito), score (punti), percent (percentuale) oppure
	// answer:<chiave della domanda>.
	Source string `json:"source"`
	// Field: la chiave del campo da scrivere.
	Field string `json:"field"`
	// Map traduce il valore di partenza nell'opzione del campo. Per score e percent su un campo a
	// scelta le chiavi sono i minimi numerici di ogni fascia («0», «40», «70»): vale la fascia più
	// alta raggiunta. Su un campo numerico score e percent si scrivono come numero, senza map.
	Map map[string]string `json:"map,omitempty"`
}

const answerPrefix = "answer:"

// outputTypes: i tipi d'elemento su cui un tipo di valutazione di quell'ambito può scrivere,
// nell'ordine in cui si cerca il campo (prima la richiesta o il progetto, poi l'impatto o il
// work package: quello della valutazione).
func outputTypes(scope string) []string {
	switch scope {
	case ScopeRequest:
		return []string{RequestType}
	case ScopeImpact:
		return []string{RequestType, ImpactType}
	case ScopeProject:
		return []string{ProjectType}
	case ScopeWorkPackage:
		return []string{ProjectType, WorkPackageType}
	}
	return nil
}

// isNumericField dice se il campo accetta un numero.
func isNumericField(c engine.FieldChoice) bool {
	return !c.Multi && (c.DataType == "integer" || c.DataType == "decimal")
}

// validateOutputs controlla i campi di uscita di un tipo: il campo deve esistere sul tipo
// d'elemento dell'ambito e i valori mappati devono essere opzioni valide.
func (s *Service) validateOutputs(ctx context.Context, tx pgx.Tx, scope, templateKey string, outcomes []Outcome, outs []OutputField) error {
	if len(outs) > 20 {
		return engine.InvalidCode("validation.reviews.output_too_many", "output_fields", "troppi campi di uscita (massimo 20)")
	}
	if len(outs) == 0 {
		return nil
	}
	fields, err := s.outputFieldChoices(ctx, tx, scope)
	if err != nil {
		return err
	}
	oks := map[string]bool{}
	for _, o := range outcomes {
		oks[o.Key] = true
	}
	def, err := publishedOutputTemplate(ctx, tx, templateKey)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for i, o := range outs {
		path := fmt.Sprintf("output_fields[%d]", i)
		c, ok := fields[o.Field]
		if !ok {
			return engine.InvalidParams("validation.reviews.output_field_unknown", path+".field", map[string]any{"field": o.Field},
				"il campo %q non è di un elemento a cui si applica questa valutazione", o.Field)
		}
		if seen[o.Field] {
			return engine.InvalidParams("validation.reviews.output_field_repeated", path+".field", map[string]any{"field": c.Name},
				"il campo %q è scritto da due voci", c.Name)
		}
		seen[o.Field] = true
		if err := validateOutputSource(path, o, c, def, templateKey); err != nil {
			return err
		}
		if err := validateOutputMap(path, o, c, oks); err != nil {
			return err
		}
	}
	return nil
}

// outputFieldChoices raccoglie i campi su cui un tipo di quell'ambito può scrivere (il primo tipo che ha il campo vince).
func (s *Service) outputFieldChoices(ctx context.Context, tx pgx.Tx, scope string) (map[string]engine.FieldChoice, error) {
	fields := map[string]engine.FieldChoice{}
	for _, tk := range outputTypes(scope) {
		m, err := s.eng.FieldChoices(ctx, tx, tk)
		if err != nil {
			return nil, err
		}
		for k, c := range m {
			if _, ok := fields[k]; !ok {
				fields[k] = c
			}
		}
	}
	return fields, nil
}

// publishedOutputTemplate legge il modello pubblicato del tipo, contro cui si controllano le risposte (answer:<domanda>); nil se non ce n'è.
func publishedOutputTemplate(ctx context.Context, tx pgx.Tx, templateKey string) (*Definition, error) {
	if templateKey == "" {
		return nil, nil
	}
	raw, err := reviewsql.New(tx).PublishedTemplateDefinition(ctx, templateKey)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err != nil {
		return nil, nil
	}
	def := &Definition{}
	if err := json.Unmarshal(raw, def); err != nil {
		return nil, err
	}
	return def, nil
}

// validateOutputSource controlla l'origine del valore (esito, punteggio, percentuale o una risposta) e, per una risposta, che la domanda esista e stia nel campo.
func validateOutputSource(path string, o OutputField, c engine.FieldChoice, def *Definition, templateKey string) error {
	src := o.Source
	switch {
	case src == "outcome", src == "score", src == "percent":
	case strings.HasPrefix(src, answerPrefix) && keyRe.MatchString(strings.TrimPrefix(src, answerPrefix)):
	default:
		return engine.InvalidCode("validation.reviews.output_source_invalid", path+".source", "origine non ammessa (esito, punteggio, percentuale o una risposta)")
	}
	if strings.HasPrefix(src, answerPrefix) && def != nil {
		key := strings.TrimPrefix(src, answerPrefix)
		q, _ := def.question(key)
		if q == nil {
			return engine.InvalidParams("validation.reviews.output_answer_unknown", path+".source", map[string]any{"question": key, "template": templateKey},
				"la domanda %q non è nel modello pubblicato %q", key, templateKey)
		}
		if msg := answerFitsField(q, c, len(o.Map) > 0); msg != "" {
			return engine.InvalidParams("validation.reviews.output_answer_type", path+".source", map[string]any{"question": key, "field": c.Name},
				"la risposta %q non si scrive nel campo %q: %s", key, c.Name, msg)
		}
		if v, ok := unknownAnswer(q, o.Map); ok {
			return engine.InvalidParamPair("validation.reviews.output_answer_value", path+".map", "question", q.Label, "answer", v,
				"%q non è una risposta possibile alla domanda %q", v, q.Label)
		}
	}
	return nil
}

// validateOutputMap controlla la traduzione dei valori nelle opzioni del campo: opzioni esistenti, esiti del tipo, fasce numeriche.
func validateOutputMap(path string, o OutputField, c engine.FieldChoice, oks map[string]bool) error {
	src := o.Source
	numeric := src == "score" || src == "percent"
	switch {
	case src == "outcome" && len(c.Options) == 0 && c.DataType != "string" && c.DataType != "text":
		return engine.InvalidParam("validation.reviews.output_outcome_text", path+".field", "field", c.Name,
			"l'esito si scrive in un campo di testo o a scelta: «%s» non lo è", c.Name)
	case numeric && isNumericField(c) && len(o.Map) == 0:
		return nil
	case numeric && len(c.Options) == 0:
		return engine.InvalidParams("validation.reviews.output_numeric", path+".field", map[string]any{"field": c.Name},
			"il punteggio si scrive in un campo numerico o in un campo a scelta con le fasce: «%s» non lo è", c.Name)
	case len(c.Options) == 0 && len(o.Map) > 0:
		return engine.InvalidParams("validation.reviews.output_no_options", path+".map", map[string]any{"field": c.Name},
			"il campo %q non ha opzioni: togli la traduzione", c.Name)
	case len(c.Options) > 0 && len(o.Map) == 0:
		return engine.InvalidParams("validation.reviews.output_map_required", path+".map", map[string]any{"field": c.Name},
			"il campo %q è a scelta: indica quale opzione scrivere", c.Name)
	}
	for from, to := range o.Map {
		if len(c.Options) > 0 && !slices.ContainsFunc(c.Options, func(x string) bool { return strings.EqualFold(x, to) }) {
			return engine.InvalidParams("validation.reviews.output_option_unknown", path+".map", map[string]any{"field": c.Name, "option": to},
				"%q non è un'opzione del campo %q", to, c.Name)
		}
		switch {
		case src == "outcome" && !oks[from]:
			return engine.InvalidParams("validation.reviews.output_outcome_unknown", path+".map", map[string]any{"outcome": from},
				"l'esito %q non è tra quelli del tipo", from)
		case numeric:
			if _, err := strconv.ParseFloat(from, 64); err != nil {
				return engine.InvalidParams("validation.reviews.output_band_invalid", path+".map", map[string]any{"band": from},
					"la fascia %q deve essere un numero (il minimo della fascia)", from)
			}
		}
	}
	return nil
}

// answerFitsField dice se la risposta a una domanda si può scrivere nel campo: con una traduzione (map)
// vale per ogni domanda a risposta semplice; senza, il tipo della domanda deve andare d'accordo col
// campo. Restituisce il motivo se non va.
func answerFitsField(q *Question, c engine.FieldChoice, mapped bool) string {
	switch q.Type {
	case QAttachment, QMatrix:
		return "una domanda di questo tipo non si copia in un campo"
	}
	if mapped {
		if q.Type == QMulti {
			return "una risposta a scelta multipla non si traduce: legala a un campo a più valori senza traduzione"
		}
		return ""
	}
	return answerFitsFieldDirect(q, c)
}

// unknownAnswer cerca nella traduzione una risposta che la domanda non prevede: non scatterebbe mai, e chi configura
// crederebbe il contrario. Di una domanda a risposta libera (testo, numero, scala) non si può dire.
func unknownAnswer(q *Question, m map[string]string) (string, bool) {
	var known []string
	switch q.Type {
	case QYesNo:
		known = []string{"true", "false"}
	case QSingle:
		for _, o := range q.Options {
			known = append(known, o.Value)
		}
	default:
		return "", false
	}
	for _, v := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(known, v) {
			return v, true
		}
	}
	return "", false
}

// answerFitsFieldDirect dice se il tipo della domanda va d'accordo col campo senza una traduzione.
func answerFitsFieldDirect(q *Question, c engine.FieldChoice) string {
	switch q.Type {
	case QYesNo:
		if c.DataType == "boolean" && !c.Multi {
			return ""
		}
		return "serve un campo sì/no, oppure indica la traduzione"
	case QNumber, QScale:
		if (c.DataType == "integer" || c.DataType == "decimal") && !c.Multi {
			return ""
		}
		return "serve un campo numerico, oppure indica la traduzione"
	case QDate:
		if c.DataType == "date" && !c.Multi {
			return ""
		}
		return "serve un campo data"
	case QText, QSingle:
		if (c.DataType == "string" || c.DataType == "text") && !c.Multi {
			return ""
		}
		return "serve un campo di testo, oppure indica la traduzione"
	case QMulti:
		if c.DataType == "enum" && c.Multi {
			return ""
		}
		return "serve un campo a più valori"
	}
	return ""
}

// outputValues calcola i valori da scrivere alla conclusione, per campo. Le voci senza un valore
// (nessuna risposta, esito non tradotto, nessun punteggio) non scrivono nulla. La mappa resta:
// le chiavi sono i campi personalizzati scelti dall'organizzazione e i valori hanno il tipo del
// campo (testo, numero, elenco), come li vuole SetFieldsBySystem.
func outputValues(outs []OutputField, o *Outcome, ev *Evaluation, answers map[string]any, choices map[string]engine.FieldChoice) map[string]any {
	vals := map[string]any{}
	for _, f := range outs {
		c := choices[f.Field]
		var raw string
		switch {
		case f.Source == "outcome":
			raw = o.Key
			if len(f.Map) == 0 {
				vals[f.Field] = o.Label
				continue
			}
		case f.Source == "score" || f.Source == "percent":
			if ev == nil || !ev.Scored {
				continue
			}
			n := ev.Score
			if f.Source == "percent" {
				n = ev.Percent
			}
			if len(f.Map) == 0 {
				vals[f.Field] = n
				continue
			}
			if band, ok := bandOf(f.Map, n); ok {
				vals[f.Field] = optionValue(c, band)
			}
			continue
		case strings.HasPrefix(f.Source, answerPrefix):
			key := strings.TrimPrefix(f.Source, answerPrefix)
			v, ok := answers[key]
			if !ok || v == nil || (ev != nil && !ev.Visible[key]) {
				continue
			}
			raw = answerText(v)
			if len(f.Map) == 0 {
				vals[f.Field] = v
				continue
			}
		}
		if to, ok := f.Map[raw]; ok {
			vals[f.Field] = optionValue(c, to)
		}
	}
	return vals
}

// optionValue adatta l'opzione al campo: un campo a più valori vuole un elenco.
func optionValue(c engine.FieldChoice, v string) any {
	if c.Multi {
		return []any{v}
	}
	return v
}

// answerText è la risposta come testo, per cercarla nella traduzione.
func answerText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []any:
		if len(x) == 1 {
			return answerText(x[0])
		}
	}
	return fmt.Sprint(v)
}

// bandOf sceglie la fascia: la chiave numerica più alta che non supera il valore.
func bandOf(m map[string]string, n float64) (string, bool) {
	type band struct {
		min float64
		to  string
	}
	var bs []band
	for k, to := range m {
		if f, err := strconv.ParseFloat(k, 64); err == nil {
			bs = append(bs, band{f, to})
		}
	}
	sort.Slice(bs, func(i, j int) bool { return bs[i].min > bs[j].min })
	for _, b := range bs {
		if n >= b.min {
			return b.to, true
		}
	}
	return "", false
}

// fieldsWritten è la voce di storia dei campi scritti da una valutazione conclusa.
type fieldsWritten struct {
	Review string   `json:"review"`
	Type   string   `json:"type"`
	Fields []string `json:"fields"`
}

// writeOutputs scrive i campi di uscita sull'elemento della valutazione (il work package o
// l'impatto se il campo è suo, altrimenti la richiesta o il progetto) e fa scattare le regole
// «review:<tipo>» del processo della richiesta o del progetto. Dopo il passaggio di sistema
// della valutazione.
func (s *Service) writeOutputs(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, o *Outcome, proposed string) error {
	raw, err := reviewsql.New(tx).TypeOutputFields(ctx, r.TypeID)
	if err != nil {
		return err
	}
	var outs []OutputField
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &outs); err != nil {
			return err
		}
	}
	ev, _, err := s.evaluate(ctx, tx, r)
	if err != nil {
		return err
	}
	if len(outs) > 0 {
		if err := s.writeOutputFields(ctx, tx, actor, r, o, ev, outs); err != nil {
			return err
		}
	}
	// Le regole «review:<tipo>» e «review:*» del processo della richiesta o del progetto.
	return s.runReviewEvents(ctx, tx, actor, r, o, ev, proposed)
}

// writeOutputFields scrive nei campi della richiesta (o del progetto) e dell'impatto (o del work package) i valori che la valutazione conclusa produce, e lo annota nella storia.
func (s *Service) writeOutputFields(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, o *Outcome, ev *Evaluation, outs []OutputField) error {
	mainType, subType := RequestType, ImpactType
	if r.OnProject {
		mainType, subType = ProjectType, WorkPackageType
	}
	mainFields, err := s.eng.FieldChoices(ctx, tx, mainType)
	if err != nil {
		return err
	}
	subFields := map[string]engine.FieldChoice{}
	if r.ImpactID != nil {
		if subFields, err = s.eng.FieldChoices(ctx, tx, subType); err != nil {
			return err
		}
	}
	choices := map[string]engine.FieldChoice{}
	forMain, forSub := []OutputField{}, []OutputField{}
	for _, f := range outs {
		if c, ok := mainFields[f.Field]; ok {
			choices[f.Field] = c
			forMain = append(forMain, f)
		} else if c, ok := subFields[f.Field]; ok {
			choices[f.Field] = c
			forSub = append(forSub, f)
		}
	}
	answers := r.answerValues()
	origin := "valutazione " + r.Key
	for _, t := range []struct {
		id   string
		outs []OutputField
	}{{r.RequestID, forMain}, {sqlval.Deref(r.ImpactID), forSub}} {
		if t.id == "" || len(t.outs) == 0 {
			continue
		}
		vals := outputValues(t.outs, o, ev, answers, choices)
		changed, err := s.eng.SetFieldsBySystem(ctx, tx, actor, t.id, vals, origin)
		if err != nil {
			return err
		}
		if len(changed) > 0 {
			names := make([]string, len(changed))
			for i, k := range changed {
				names[i] = choices[k].Name
			}
			if err := engine.AddActivity(ctx, tx, t.id, actor.MemberID, "review", "fields_written",
				fieldsWritten{Review: r.Key, Type: r.TypeName, Fields: names}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// runReviewEvents fa scattare le regole «review:<tipo>» e «review:*» del processo della richiesta o del progetto, e dell'elemento valutato se è un impatto o un work package.
func (s *Service) runReviewEvents(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, o *Outcome, ev *Evaluation, proposed string) error {
	facts := engine.Facts{}
	facts.Set("assessment.type", r.TypeKey, r.TypeName)
	facts.Set("assessment.outcome", o.Key, o.Label)
	facts.Set("assessment.polarity", o.Polarity)
	if proposed != "" {
		facts.Set("assessment.proposed", proposed)
	}
	if ev != nil && ev.Scored {
		facts.Set("assessment.score", ev.Score)
		facts.Set("assessment.percentage", ev.Percent)
	}
	events := []string{"review:" + r.TypeKey, "review:*"}
	if err := s.eng.RunEvent(ctx, tx, actor, r.RequestID, events, facts); err != nil {
		return err
	}
	// Una valutazione di work package (o di impatto) fa scattare le regole anche dell'elemento che
	// ha valutato, non solo quelle del progetto (o della richiesta).
	if r.ImpactID != nil {
		return s.eng.RunEvent(ctx, tx, actor, *r.ImpactID, events, facts)
	}
	return nil
}
