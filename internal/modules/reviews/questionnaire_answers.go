package reviews

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"regia/internal/engine"
)

// NormalizeValue controlla una risposta e la porta nella forma salvata. nil = nessuna risposta.
func (q *Question) NormalizeValue(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch q.Type {
	case QText:
		return q.normalizeText(v)
	case QSingle:
		return q.normalizeSingle(v)
	case QMulti:
		return q.normalizeMulti(v)
	case QYesNo:
		return q.normalizeYesNo(v)
	case QNumber:
		return q.normalizeNumber(v)
	case QDate:
		return q.normalizeDate(v)
	case QScale:
		return q.normalizeScale(v)
	case QMatrix:
		return q.normalizeMatrix(v)
	case QAttachment:
		return q.normalizeAttachments(v)
	}
	return nil, engine.InvalidCode("validation.reviews.answer_type_unknown", "answers."+q.Key, "tipo di domanda sconosciuto")
}

// normalizeText controlla che la risposta sia un testo (ripulito e con il limite di lunghezza).
func (q *Question) normalizeText(v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, engine.InvalidCode("validation.reviews.answer_text_required", "answers."+q.Key, "serve un testo")
	}
	s = strings.TrimSpace(s)
	if len(s) > 20000 {
		return nil, engine.TooLong("answers."+q.Key, 20000, "testo troppo lungo (massimo 20000 caratteri)")
	}
	if s == "" {
		return nil, nil
	}
	return s, nil
}

// normalizeSingle controlla che la risposta sia una delle scelte, con il valore scritto come nel modello.
func (q *Question) normalizeSingle(v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, engine.InvalidCode("validation.reviews.answer_choice_required", "answers."+q.Key, "serve una delle scelte")
	}
	if s == "" {
		return nil, nil
	}
	for _, o := range q.Options {
		if strings.EqualFold(o.Value, s) {
			return o.Value, nil
		}
	}
	return nil, engine.InvalidParams("validation.reviews.answer_not_choice", "answers."+q.Key, map[string]any{"value": s}, "%q non è una delle scelte", s)
}

// normalizeMulti controlla che la risposta sia un elenco di scelte senza ripetizioni.
func (q *Question) normalizeMulti(v any) (any, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, engine.InvalidCode("validation.reviews.answer_choices_required", "answers."+q.Key, "serve un elenco di scelte")
	}
	out := []string{}
	for _, x := range list {
		s, _ := x.(string)
		found := false
		for _, o := range q.Options {
			if strings.EqualFold(o.Value, s) {
				if !slices.Contains(out, o.Value) {
					out = append(out, o.Value)
				}
				found = true
			}
		}
		if !found {
			return nil, engine.InvalidParams("validation.reviews.answer_not_choice", "answers."+q.Key, map[string]any{"value": s}, "%q non è una delle scelte", s)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// normalizeYesNo controlla che la risposta sia sì o no.
func (q *Question) normalizeYesNo(v any) (any, error) {
	b, ok := v.(bool)
	if !ok {
		return nil, engine.InvalidCode("validation.reviews.answer_yesno", "answers."+q.Key, "serve sì o no")
	}
	return b, nil
}

// normalizeNumber controlla che la risposta sia un numero entro minimo e massimo.
func (q *Question) normalizeNumber(v any) (any, error) {
	n, ok := v.(float64)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
		return nil, engine.InvalidCode("validation.reviews.answer_number", "answers."+q.Key, "serve un numero")
	}
	if q.Min != nil && n < *q.Min {
		return nil, engine.InvalidParams("validation.reviews.answer_min", "answers."+q.Key, map[string]any{"min": *q.Min}, "il minimo è %v", *q.Min)
	}
	if q.Max != nil && n > *q.Max {
		return nil, engine.InvalidParams("validation.reviews.answer_max", "answers."+q.Key, map[string]any{"max": *q.Max}, "il massimo è %v", *q.Max)
	}
	return n, nil
}

// normalizeDate controlla che la risposta sia una data AAAA-MM-GG.
func (q *Question) normalizeDate(v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, engine.DateInvalid("answers."+q.Key, "serve una data AAAA-MM-GG")
	}
	if s == "" {
		return nil, nil
	}
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return nil, engine.DateInvalid("answers."+q.Key, "serve una data AAAA-MM-GG")
	}
	return s, nil
}

// normalizeScale controlla che la risposta sia un intero nella scala.
func (q *Question) normalizeScale(v any) (any, error) {
	n, ok := v.(float64)
	lo, hi := q.scaleRange()
	if !ok || math.IsNaN(n) || n != math.Trunc(n) {
		return nil, engine.InvalidCode("validation.reviews.answer_integer", "answers."+q.Key, "serve un numero intero")
	}
	if n < lo || n > hi {
		return nil, engine.InvalidParams("validation.reviews.answer_range", "answers."+q.Key, map[string]any{"min": lo, "max": hi}, "il valore va da %v a %v", lo, hi)
	}
	return n, nil
}

// normalizeMatrix controlla che la risposta sia una scelta per riga.
func (q *Question) normalizeMatrix(v any) (any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, engine.InvalidCode("validation.reviews.answer_row_choice", "answers."+q.Key, "serve una scelta per riga")
	}
	out := map[string]any{}
	for r, x := range m {
		c, _ := x.(string)
		if c == "" {
			continue
		}
		row, col := "", ""
		for _, o := range q.Rows {
			if strings.EqualFold(o.Value, r) {
				row = o.Value
			}
		}
		for _, o := range q.Options {
			if strings.EqualFold(o.Value, c) {
				col = o.Value
			}
		}
		if row == "" || col == "" {
			return nil, engine.InvalidParams("validation.reviews.answer_unknown_cell", "answers."+q.Key, map[string]any{"row": r, "column": c}, "riga o scelta sconosciuta: %q, %q", r, c)
		}
		out[row] = col
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// normalizeAttachments controlla che la risposta sia un elenco di allegati senza ripetizioni.
func (q *Question) normalizeAttachments(v any) (any, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, engine.InvalidCode("validation.reviews.answer_attachments_required", "answers."+q.Key, "serve un elenco di allegati")
	}
	out := []string{}
	for _, x := range list {
		s, ok := x.(string)
		if !ok || !uuidRe.MatchString(s) {
			return nil, engine.InvalidCode("validation.reviews.answer_attachment_invalid", "answers."+q.Key, "allegato non valido")
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// answerFacts trasforma una risposta nei valori di un fatto per le condizioni: le scelte
// valgono per valore ed etichetta, gli allegati per numero.
func (q *Question) answerFacts(v any) []any {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		if q.Type == QSingle {
			for _, o := range q.Options {
				if o.Value == x {
					return []any{x, o.Label}
				}
			}
		}
		return []any{x}
	case map[string]any:
		out := []any{}
		for r, c := range x {
			out = append(out, fmt.Sprintf("%s.%v", r, c))
		}
		slices.SortFunc(out, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
		return out
	case []string:
		if q.Type == QAttachment {
			return []any{float64(len(x))}
		}
		out := []any{}
		for _, s := range x {
			out = append(out, s)
		}
		return out
	case []any:
		if q.Type == QAttachment {
			return []any{float64(len(x))}
		}
		return x
	default:
		return []any{x}
	}
}

// prefill ricava la risposta proposta dai valori di un fatto.
func (q *Question) prefill(vals []any) any {
	if len(vals) == 0 {
		return nil
	}
	switch q.Type {
	case QYesNo:
		return q.prefillYesNo(vals)
	case QSingle:
		return q.prefillSingle(vals)
	case QMulti:
		return q.prefillMulti(vals)
	case QNumber, QScale:
		return q.prefillNumber(vals)
	case QDate:
		return q.prefillDate(vals)
	case QText:
		return q.prefillText(vals)
	}
	return nil
}

// prefillYesNo ricava la risposta dai valori del fatto, se ce n'è uno che vale.
func (q *Question) prefillYesNo(vals []any) any {
	for _, v := range vals {
		switch x := v.(type) {
		case bool:
			return x
		case string:
			switch strings.ToLower(x) {
			case "sì", "si", "yes", "true":
				return true
			case "no", "false":
				return false
			}
		}
	}
	return nil
}

// prefillSingle ricava la risposta dai valori del fatto, se ce n'è uno che vale.
func (q *Question) prefillSingle(vals []any) any {
	for _, v := range vals {
		if o, ok := q.matchOption(v); ok {
			return o
		}
	}
	return nil
}

// prefillMulti ricava la risposta dai valori del fatto, se ce n'è uno che vale.
func (q *Question) prefillMulti(vals []any) any {
	out := []string{}
	for _, v := range vals {
		if o, ok := q.matchOption(v); ok && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	if len(out) > 0 {
		return out
	}
	return nil
}

// prefillNumber ricava la risposta dai valori del fatto, se ce n'è uno che vale.
func (q *Question) prefillNumber(vals []any) any {
	for _, v := range vals {
		if n, ok := v.(float64); ok {
			return n
		}
	}
	return nil
}

// prefillDate ricava la risposta dai valori del fatto, se ce n'è uno che vale.
func (q *Question) prefillDate(vals []any) any {
	for _, v := range vals {
		if s, ok := v.(string); ok {
			if _, err := time.Parse(time.DateOnly, s); err == nil {
				return s
			}
		}
	}
	return nil
}

// prefillText unisce i valori del fatto in un testo solo.
func (q *Question) prefillText(vals []any) any {
	parts := []string{}
	for _, v := range vals {
		parts = append(parts, fmt.Sprint(v))
	}
	return strings.Join(parts, ", ")
}

// matchOption trova l'opzione che corrisponde al valore del fatto, per valore o per etichetta.
func (q *Question) matchOption(v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	for _, o := range q.Options {
		if strings.EqualFold(o.Value, s) || strings.EqualFold(o.Label, s) {
			return o.Value, true
		}
	}
	return "", false
}
