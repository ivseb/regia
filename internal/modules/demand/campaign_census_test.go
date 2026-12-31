package demand

import "testing"

// Nel portafoglio ci sono anche le richieste pagate dai reparti e quelle di altre campagne: i posti della gara restano
// comunque di fila, da 1.
func TestCensusPositionsCountOnlyTheRace(t *testing.T) {
	reqs := []campRequest{
		{ID: "unit-first", PaidBy: "Area clienti", AskedCents: 10, AmountCents: 10},
		{ID: "a", AskedCents: 60, AmountCents: 60},
		{ID: "b", AskedCents: 30, AmountCents: 0},
		{ID: "unit-middle", PaidBy: "Domanda", AskedCents: 10, AmountCents: 10},
		{ID: "c", AskedCents: 50, AmountCents: 50},
		{ID: "draft", AskedCents: 5, AmountCents: 5},
	}
	pos := map[string]int{"unit-first": 1, "a": 2, "b": 3, "unit-middle": 5, "c": 8}
	envelope := int64(100)
	out := &Census{}
	fillCensusItems(out, &Campaign{EnvelopeCents: &envelope}, reqs, pos, func(*string) string { return "" })

	want := map[string]int{"unit-first": 0, "a": 1, "b": 2, "unit-middle": 0, "c": 3, "draft": 0}
	for _, it := range out.Items {
		if it.Position != want[it.ID] {
			t.Errorf("%s: position %d, want %d", it.ID, it.Position, want[it.ID])
		}
	}
	if out.InsideCount != 1 || out.OverCount != 1 || out.NotNowCount != 1 || out.Unranked != 1 {
		t.Errorf("inside %d, over %d, not now %d, unranked %d", out.InsideCount, out.OverCount, out.NotNowCount, out.Unranked)
	}
}
