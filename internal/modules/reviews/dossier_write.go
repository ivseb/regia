package reviews

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// RefreshDossier rilegge i dati del dossier e precompila le domande ancora vuote. Lo chiama la
// pagina quando si apre il questionario in compilazione.
func (s *Service) RefreshDossier(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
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
	pre, err := s.dossierPrefill(ctx, tx, r, def)
	if err != nil {
		return nil, err
	}
	// Solo le domande che l'attore può compilare (le altre restano com'erano).
	vals := map[string]any{}
	for k, v := range pre {
		_, sec := def.question(k)
		if sec != nil && p.canAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
			vals[k] = v
		}
	}
	if len(vals) > 0 {
		facts, err := s.contextFacts(ctx, tx, r)
		if err != nil {
			return nil, err
		}
		if err := s.writeAnswers(ctx, tx, engine.Actor{}, r, def, facts, vals, "prefill"); err != nil {
			return nil, err
		}
	}
	return s.View(ctx, tx, actor, el.ID)
}

// answerToField converte la risposta nel valore del campo (le scelte per nome di opzione).
func answerToField(q *Question, c engine.FieldChoice, v any) (any, bool) {
	switch q.Type {
	case QYesNo:
		b, ok := v.(bool)
		return b, ok
	case QSingle:
		s, ok := v.(string)
		if !ok {
			return nil, false
		}
		if c.DataType != "enum" {
			return s, true
		}
		for _, o := range q.Options {
			if o.Value == s {
				name, ok := optionFor(c, o)
				return name, ok
			}
		}
	case QMulti:
		var out []any
		for _, x := range stringsOf(v) {
			for _, o := range q.Options {
				if o.Value == x {
					if name, ok := optionFor(c, o); ok {
						out = append(out, name)
					}
				}
			}
		}
		return out, len(out) > 0
	case QNumber:
		n, ok := v.(float64)
		return n, ok
	case QDate, QText:
		s, ok := v.(string)
		return s, ok && s != ""
	}
	return nil, false
}

// dossierWrite compila il dato dell'elemento dalle risposte appena date, ma solo se il dato è
// vuoto: un dato già dichiarato non si sovrascrive mai (la differenza resta visibile nella
// valutazione). Si scrive a nome della valutazione («valutazione VAL-12»).
func (s *Service) dossierWrite(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, def *Definition, changed map[string]any) error {
	var qs []*Question
	for k := range changed {
		if q, _ := def.question(k); q != nil && q.Dossier != "" && !strings.HasPrefix(q.Dossier, dossierAppPrefix) {
			qs = append(qs, q)
		}
	}
	if len(qs) == 0 {
		return nil
	}
	ts, err := s.dossierTargets(ctx, tx, r)
	if err != nil {
		return err
	}
	slices.SortFunc(qs, func(a, b *Question) int { return strings.Compare(a.Key, b.Key) })
	// I valori da scrivere hanno per chiave i campi personalizzati dell'elemento: non hanno una forma fissa.
	byTarget := map[string]map[string]any{}
	var order []string
	names := map[string][]string{}
	for _, q := range qs {
		t := dossierOwner(ts, q.Dossier)
		if t == nil || len(t.Facts[strings.ToLower(q.Dossier)]) > 0 {
			continue // il campo non c'è, o il dato c'è già: non si sovrascrive
		}
		v, ok := answerToField(q, t.Fields[q.Dossier], changed[q.Key])
		if !ok {
			continue
		}
		if byTarget[t.El.ID] == nil {
			byTarget[t.El.ID] = map[string]any{}
			order = append(order, t.El.ID)
		}
		byTarget[t.El.ID][q.Dossier] = v
		names[t.El.ID] = append(names[t.El.ID], t.Fields[q.Dossier].Name)
	}
	for _, id := range order {
		written, err := s.eng.SetFieldsBySystem(ctx, tx, actor, id, byTarget[id], "valutazione "+r.Key)
		if err != nil {
			return err
		}
		if len(written) == 0 {
			continue
		}
		if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "review", "dossier_written",
			struct {
				Fields  []string `json:"fields"`
				Element string   `json:"element"`
			}{names[id], id}, nil); err != nil {
			return err
		}
	}
	return nil
}
