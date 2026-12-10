package report

import (
	"testing"

	"regia/internal/engine"
)

// K23: la condizione «driver: normativo», scritta con il suggerimento del costruttore, vale anche nel modulo
// del portale, che conosce la chiave («regulatory»): prima il campo spariva per tutti.
func TestDraftFactsDriverInItaliano(t *testing.T) {
	f := draftFacts(nil, Draft{Type: "business_request", Data: map[string]any{"driver": "regulatory"}})
	for _, src := range []string{"driver: normativo", "driver: regulatory", "driver: Normativo"} {
		if !engine.MustCondition(src).Eval(f) {
			t.Errorf("%q: attesa vera per la motivazione normativa", src)
		}
	}
	if engine.MustCondition("driver: strategico").Eval(f) {
		t.Error("«driver: strategico» non deve valere per la motivazione normativa")
	}
}
