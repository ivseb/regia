package approval

import (
	"strings"
	"testing"
)

// Le regole con condizione libera (When.If): dove non ci sono soglie (cancelli di fase) quelle con condizione
// vengono prima e l'ultima, senza, vale per tutto il resto; dove le soglie ci sono, la condizione non copre.

func steps() []Step { return []Step{{Approvers: []Approver{{Role: "sponsor"}}}} }

func TestCheckIfWithoutThresholds(t *testing.T) {
	none := &PolicySummary{Thresholds: ThresholdNone}
	chiave := func(err error) string {
		if err == nil {
			return ""
		}
		return err.Error()
	}
	cases := []struct {
		nome  string
		rules []Rule
		want  string // sottostringa dell'errore, vuota = valida
	}{
		{"un solo elenco senza condizioni", []Rule{{Steps: steps()}}, ""},
		{"due elenchi senza condizioni", []Rule{{Steps: steps()}, {Steps: steps()}}, "soglie"},
		{"se grande poi per tutti", []Rule{{When: When{If: "dimensione: grande"}, Steps: steps()}, {Steps: steps()}}, ""},
		{"l'ultima ha la condizione", []Rule{{When: When{If: "dimensione: grande"}, Steps: steps()}}, "tutto il resto"},
		{"regola senza condizione non ultima", []Rule{{Steps: steps()}, {When: When{If: "dimensione: grande"}, Steps: steps()}, {Steps: steps()}}, "non scatta mai"},
		{"condizione illeggibile", []Rule{{When: When{If: "dimensione:"}, Steps: steps()}, {Steps: steps()}}, "condizione"},
		{"condizione e importo dove non ci sono soglie", []Rule{{When: When{If: "dimensione: grande", Driver: "x"}, Steps: steps()}, {Steps: steps()}}, "soglie"},
	}
	for _, c := range cases {
		got := chiave(checkIf(none, c.rules))
		if (c.want == "") != (got == "") || (c.want != "" && !strings.Contains(got, c.want)) {
			t.Errorf("%s: atteso %q, ottenuto %q", c.nome, c.want, got)
		}
	}
}

func TestCheckOrderConditionDoesNotCover(t *testing.T) {
	sum := &PolicySummary{Thresholds: ThresholdAmount, Area: AreaProcess}
	cinque := int64(5_000_000)
	// Una regola con condizione e senza limiti non rende irraggiungibile la seguente, e non basta come «per tutti».
	ok := []Rule{{When: When{If: "dimensione: grande"}, Steps: steps()}, {When: When{AmountLTE: &cinque}, Steps: steps()}, {Steps: steps()}}
	if err := checkOrder(sum, ok); err != nil {
		t.Fatalf("regole valide: %v", err)
	}
	solo := []Rule{{When: When{AmountLTE: &cinque}, Steps: steps()}, {When: When{If: "dimensione: grande"}, Steps: steps()}}
	if err := checkOrder(sum, solo); err == nil {
		t.Fatal("la condizione libera non copre «tutto il resto»: serve una regola finale senza condizione")
	}
}

func TestMatchesThresholdsOnly(t *testing.T) {
	cento := int64(10_000)
	f := Facts{AmountCents: &cento, Driver: "normativo"}
	if !matches(When{If: "x: y"}, f) {
		t.Error("la condizione libera non entra in matches: si valuta a parte")
	}
	if matches(When{AmountLTE: new(int64)}, f) {
		t.Error("l'importo oltre il limite non vale")
	}
	if !(When{If: " "}).empty() {
		t.Error("una condizione vuota non conta")
	}
	if (When{If: "dimensione: grande"}).empty() {
		t.Error("una condizione scritta non è una regola vuota")
	}
}
