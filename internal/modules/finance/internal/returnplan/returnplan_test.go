package returnplan

import "testing"

// Chi riceve da più lavori ha una riga sola con la somma, nell'ordine in cui compare; chi non riceve niente non compare.
func TestTargetsSumsByParentInOrder(t *testing.T) {
	got := Targets([]ReturnLine{
		{ParentID: "b", ParentLabel: "Sviluppo", ReturnCents: 500},
		{ParentID: "c", ParentLabel: "Esercizio"},
		{ParentID: "a", ParentLabel: "Clienti", ReturnCents: 200},
		{ParentID: "b", ParentLabel: "Sviluppo", ReturnCents: 300},
	})
	if len(got) != 2 || got[0].ParentID != "b" || got[0].Cents != 800 || got[1].ParentID != "a" || got[1].Cents != 200 {
		t.Fatalf("raggruppamento: %+v", got)
	}
}
