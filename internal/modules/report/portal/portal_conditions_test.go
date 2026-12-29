package portal

import (
	"regia/internal/modules/demand"
	"testing"

	"regia/internal/engine"
)

// La condizione «driver: normativo», scritta con il suggerimento del costruttore, vale anche nel modulo
// del portale, che conosce la chiave («regulatory»): prima il campo spariva per tutti.
func TestDraftFactsDriverInItalian(t *testing.T) {
	f := DraftFacts(nil, demand.Drivers{{Key: "regulatory"}}, Draft{Type: "business_request", Data: map[string]any{"driver": "regulatory"}})
	for _, src := range []string{"driver: normativo", "driver: regulatory", "driver: Normativo"} {
		if !engine.MustCondition(src).Eval(f) {
			t.Errorf("%q: attesa vera per la motivazione normativa", src)
		}
	}
	if engine.MustCondition("driver: strategico").Eval(f) {
		t.Error("«driver: strategico» non deve valere per la motivazione normativa")
	}
}
