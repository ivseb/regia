package engine

import (
	"slices"
	"testing"
)

// Confronto tra due fatti: «stima_max: <= {budget_approvato}».
func TestConditionRiferimentoAFatto(t *testing.T) {
	f := Facts{}
	f.Set("stima_max", 80000.0)
	f.Set("budget_approvato", 100000.0)
	f.Set("costo", 120000.0)
	f.Set("inizio", "2026-03-01")
	f.Set("fine", "2026-09-30")
	f.Set("a", "Alfa")
	f.Set("b", "alfa")

	cases := []struct {
		src  string
		want bool
	}{
		{"stima_max: <= {budget_approvato}", true},
		{"stima_max: <={budget_approvato}", true},
		{"stima_max: < {budget_approvato}", true},
		{"stima_max: > {budget_approvato}", false},
		{"costo: > {budget_approvato}", true},
		{"costo: >= {budget_approvato}", true},
		{"costo: <= {budget_approvato}", false},
		{"-costo: > {budget_approvato}", false},
		{"-stima_max: > {budget_approvato}", true},
		{"stima_max: {budget_approvato}", false},
		{"fine: > {inizio}", true},
		{"fine: < {inizio}", false},
		{"a: {b}", true},
		{"a: {B}", true},
		// Fatto mancante da uno dei due lati: falso, e vero con la negazione.
		{"stima_max: <= {non_c_e}", false},
		{"-stima_max: <= {non_c_e}", true},
		{"manca: <= {budget_approvato}", false},
		{"-manca: <= {budget_approvato}", true},
		// Più valori: basta uno.
		{"stima_max: > {budget_approvato}, <= {costo}", true},
		{"stima_max: <= {budget_approvato} costo: <= {budget_approvato}", false},
		{"costo: <= {budget_approvato} oppure stima_max: <= {budget_approvato}", true},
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
	c := MustCondition("stima_max: <= {budget_approvato} costo: > {budget_approvato}, {altro}")
	if got := c.Keys(); !slices.Equal(got, []string{"stima_max", "budget_approvato", "costo", "altro"}) {
		t.Errorf("Keys = %v", got)
	}
	if got := c.Refs(); !slices.Equal(got, []string{"budget_approvato", "altro"}) {
		t.Errorf("Refs = %v", got)
	}
	if got := MustCondition("stima_max: <= {budget_approvato}").Phrase(map[string]string{"stima_max": "Stima massima", "budget_approvato": "Budget approvato (euro)"}); got != "Stima massima è al massimo Budget approvato" {
		t.Errorf("Phrase = %q", got)
	}
}
