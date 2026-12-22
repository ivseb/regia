//go:build devtools

// Letture tipate di risposte JSON anonime e piccole conversioni, condivise da tutte le aree.

package itest

import (
	"encoding/json"
	"strconv"
)

// entriesOf sono le voci di una chiave in un elenco di «Da fare» (decisions, waiting) o nelle approvazioni da decidere.
func entriesOf(items any, field, key string) (out []map[string]any) {
	list, _ := items.([]any)
	for _, x := range list {
		if m := x.(map[string]any); m[field] == key {
			out = append(out, m)
		}
	}
	return out
}

func fmtJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func i64(v any) int64 { f, _ := v.(float64); return int64(f) }

func chgObj(v any) map[string]any { m, _ := v.(map[string]any); return m }

func chgList(v any) []any { l, _ := v.([]any); return l }

func cList(v any) []any { l, _ := v.([]any); return l }

func cObj(v any) map[string]any { m, _ := v.(map[string]any); return m }

func obj0(v any) map[string]any { m, _ := v.(map[string]any); return m }

func asList(v any) []any { l, _ := v.([]any); return l }

func asObj(v any) map[string]any { m, _ := v.(map[string]any); return m }

func itoa(n int) string { return strconv.Itoa(n) }

func toStrings(v any) []string {
	var out []string
	for _, x := range func() []any { l, _ := v.([]any); return l }() {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}

func listOf(v any) []any { l, _ := v.([]any); return l }

func params(m map[string]any) map[string]any {
	p, _ := m["params"].(map[string]any)
	return p
}

func str(v any) string { s, _ := v.(string); return s }
