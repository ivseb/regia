package engine

import (
	"slices"
	"testing"
)

// Confronto tra due fatti: «estimate_max: <= {approved_budget}».
func TestConditionRiferimentoAFatto(t *testing.T) {
	f := Facts{}
	f.Set("estimate_max", 80000.0)
	f.Set("approved_budget", 100000.0)
	f.Set("cost", 120000.0)
	f.Set("start", "2026-03-01")
	f.Set("end", "2026-09-30")
	f.Set("a", "Alfa")
	f.Set("b", "alfa")

	cases := []struct {
		src  string
		want bool
	}{
		{"estimate_max: <= {approved_budget}", true},
		{"estimate_max: <={approved_budget}", true},
		{"estimate_max: < {approved_budget}", true},
		{"estimate_max: > {approved_budget}", false},
		{"cost: > {approved_budget}", true},
		{"cost: >= {approved_budget}", true},
		{"cost: <= {approved_budget}", false},
		{"-cost: > {approved_budget}", false},
		{"-estimate_max: > {approved_budget}", true},
		{"estimate_max: {approved_budget}", false},
		{"end: > {start}", true},
		{"end: < {start}", false},
		{"a: {b}", true},
		{"a: {B}", true},
		// Fatto mancante da uno dei due lati: falso, e vero con la negazione.
		{"estimate_max: <= {non_c_e}", false},
		{"-estimate_max: <= {non_c_e}", true},
		{"manca: <= {approved_budget}", false},
		{"-manca: <= {approved_budget}", true},
		// Più valori: basta uno.
		{"estimate_max: > {approved_budget}, <= {cost}", true},
		{"estimate_max: <= {approved_budget} cost: <= {approved_budget}", false},
		{"cost: <= {approved_budget} oppure estimate_max: <= {approved_budget}", true},
	}
	for _, c := range cases {
		cond, err := ParseCondition(c.src)
		if err != nil {
			t.Errorf("%q: errore di analisi: %v", c.src, err)
			continue
		}
		if got := cond.Eval(f); got != c.want {
			t.Errorf("%q = %v, atteso %v", c.src, got, c.want)
		}
	}
}

func TestConditionRiferimentoErrori(t *testing.T) {
	for _, src := range []string{"a: <= {", "a: <= {}", "a: {x", "a: x}", "a: <= {no spazi}", "a: <={a b}"} {
		if _, err := ParseCondition(src); err == nil {
			t.Errorf("%q: attesa un'errore di analisi", src)
		}
	}
}

func TestConditionRiferimentoChiavi(t *testing.T) {
	c := MustCondition("estimate_max: <= {approved_budget} cost: > {approved_budget}, {altro}")
	if got := c.Keys(); !slices.Equal(got, []string{"estimate_max", "approved_budget", "cost", "altro"}) {
		t.Errorf("Keys = %v", got)
	}
	if got := c.Refs(); !slices.Equal(got, []string{"approved_budget", "altro"}) {
		t.Errorf("Refs = %v", got)
	}
	if got := MustCondition("estimate_max: <= {approved_budget}").Phrase(map[string]string{"estimate_max": "Stima massima", "approved_budget": "Budget approvato (euro)"}); got != "Stima massima è al massimo Budget approvato" {
		t.Errorf("Phrase = %q", got)
	}
}
