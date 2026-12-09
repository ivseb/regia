package engine

import "testing"

func TestCampoCalcolatoTabella(t *testing.T) {
	f := &Formula{Kind: "matrix", Rows: "tipo", Cols: "crit", Options: []string{"A", "B"},
		Cells: map[string]map[string]string{"r1": {"c1": "A", "c2": "B"}}}
	defs := []FieldDef{{Key: "classe", DataType: "computed", Settings: FieldSettings{Formula: f}}}
	out := map[string]any{"tipo": "r1", "crit": "c2"}
	computeAll(defs, out)
	if out["classe"] != "B" {
		t.Fatalf("classe = %v", out["classe"])
	}
	out["crit"] = "c9" // cella mancante: valore vuoto
	computeAll(defs, out)
	if _, ok := out["classe"]; ok {
		t.Fatalf("cella mancante: il valore deve essere vuoto, è %v", out["classe"])
	}
	// Forzatura: il calcolo la rispetta finché non si torna al calcolo.
	out["crit"] = "c1"
	if err := computedInput(defs[0], out, map[string]any{"override": true, "value": "b"}); err == nil {
		t.Fatal("la forzatura senza motivazione deve essere rifiutata")
	}
	if err := computedInput(defs[0], out, map[string]any{"override": true, "value": "b", "reason": "deciso dal comitato"}); err != nil {
		t.Fatal(err)
	}
	computeAll(defs, out)
	if out["classe"] != "B" || overridesOf(out)["classe"] == nil {
		t.Fatalf("forzatura persa: %v", out)
	}
	if err := computedInput(defs[0], out, map[string]any{"override": false}); err != nil {
		t.Fatal(err)
	}
	computeAll(defs, out)
	if out["classe"] != "A" || overridesOf(out) != nil {
		t.Fatalf("ritorno al calcolo: %v", out)
	}
	if err := computedInput(defs[0], out, "C"); err == nil {
		t.Fatal("la scrittura a mano deve essere rifiutata")
	}
}

func TestCampoCalcolatoPercentuale(t *testing.T) {
	rate := 15.0
	defs := []FieldDef{
		{Key: "test", DataType: "computed", Settings: FieldSettings{Formula: &Formula{Kind: "percent", Of: "sviluppo", Rate: &rate}}},
		{Key: "collaudo", DataType: "computed", Settings: FieldSettings{Formula: &Formula{Kind: "percent", Of: "test", RateField: "tasso"}}},
	}
	out := map[string]any{"sviluppo": 40.0, "tasso": 50.0}
	computeAll(defs, out)
	if out["test"] != 6.0 || out["collaudo"] != 3.0 {
		t.Fatalf("percentuali: %v", out)
	}
	delete(out, "sviluppo")
	computeAll(defs, out)
	if _, ok := out["test"]; ok {
		t.Fatalf("senza base nessun valore: %v", out)
	}
	if _, ok := out["collaudo"]; ok {
		t.Fatalf("la catena si svuota: %v", out)
	}
}
