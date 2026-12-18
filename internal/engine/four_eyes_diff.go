package engine

import (
	"encoding/json"
	"reflect"
	"slices"
)

// FieldChanges confronta due valori a livello di campo e li racconta come frasi di «Cosa cambia»
// ({code, params}, tradotte dall'interfaccia):
//   - field: un campo è cambiato (field, before, after);
//   - item_added, item_removed, item_changed: negli elenchi di oggetti con id, key o name,
//     una voce aggiunta, tolta o cambiata (field, name).
//
// Sono ignorati i campi di ignore e quelli tecnici (id, updated_at...). Serve alle voci sensibili
// che non hanno già un'anteprima propria (come «Chi approva»).
func FieldChanges(before, after any, ignore ...string) []SensitiveChange {
	b, a := asMap(before), asMap(after)
	skip := append([]string{"updated_at", "updated_by", "created_at"}, ignore...)
	keys := map[string]bool{}
	for k := range b {
		keys[k] = true
	}
	for k := range a {
		keys[k] = true
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		if !slices.Contains(skip, k) {
			names = append(names, k)
		}
	}
	slices.Sort(names)
	out := []SensitiveChange{}
	for _, k := range names {
		bv, av := b[k], a[k]
		if same(bv, av) {
			continue
		}
		if bl, ok1 := bv.([]any); ok1 || bv == nil {
			if al, ok2 := av.([]any); ok2 || av == nil {
				if items, ok := listChanges(k, bl, al); ok {
					out = append(out, items...)
					continue
				}
			}
		}
		out = append(out, SensitiveChange{Code: "field", Params: map[string]any{"field": k, "before": bv, "after": av}})
	}
	return out
}

func asMap(v any) map[string]any {
	if v == nil {
		return map[string]any{}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return map[string]any{}
	}
	return m
}

// same: uguali, trattando vuoto, nullo, falso e zero come «niente».
func same(a, b any) bool {
	empty := func(v any) bool {
		switch x := v.(type) {
		case nil:
			return true
		case string:
			return x == ""
		case []any:
			return len(x) == 0
		}
		return false
	}
	if empty(a) && empty(b) {
		return true
	}
	return reflect.DeepEqual(a, b)
}

func identOf(m map[string]any) string {
	for _, k := range []string{"id", "key", "name"} {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func labelOf(m map[string]any) string {
	for _, k := range []string{"name", "title", "label", "key", "id"} {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// listChanges: le voci aggiunte, tolte e cambiate di due elenchi di oggetti identificabili.
func listChanges(field string, before, after []any) ([]SensitiveChange, bool) {
	index := func(l []any) (map[string]map[string]any, []string, bool) {
		out := map[string]map[string]any{}
		var order []string
		for _, x := range l {
			m, ok := x.(map[string]any)
			if !ok {
				return nil, nil, false
			}
			id := identOf(m)
			if id == "" || out[id] != nil {
				return nil, nil, false
			}
			out[id] = m
			order = append(order, id)
		}
		return out, order, true
	}
	bi, border, ok1 := index(before)
	ai, aorder, ok2 := index(after)
	if !ok1 || !ok2 {
		return nil, false
	}
	var out []SensitiveChange
	for _, id := range aorder {
		old, was := bi[id]
		name := labelOf(ai[id])
		switch {
		case !was:
			out = append(out, SensitiveChange{Code: "item_added", Params: map[string]any{"field": field, "name": name}})
		case !same(old, ai[id]):
			out = append(out, SensitiveChange{Code: "item_changed", Params: map[string]any{"field": field, "name": name, "detail": detail(old, ai[id])}})
		}
	}
	for _, id := range border {
		if _, still := ai[id]; !still {
			out = append(out, SensitiveChange{Code: "item_removed", Params: map[string]any{"field": field, "name": labelOf(bi[id])}})
		}
	}
	return out, true
}

// detail dice quali campi di una voce sono cambiati, in breve.
func detail(before, after map[string]any) string {
	var ks []string
	for k := range after {
		if !same(before[k], after[k]) && k != "updated_at" {
			ks = append(ks, k)
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok && !slices.Contains(ks, k) {
			ks = append(ks, k)
		}
	}
	slices.Sort(ks)
	return joinKeys(ks)
}

func joinKeys(ks []string) string {
	s := ""
	for i, k := range ks {
		if i > 0 {
			s += ", "
		}
		s += k
	}
	return s
}
