package finance

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestSplitFiscalYear(t *testing.T) {
	cases := []struct {
		name       string
		start, end string
		granShort  string
		want       []string // nome|inizio|fine
	}{
		{"FY2026", "2026-01-01", "2026-12-31", "year", []string{"FY2026|2026-01-01|2026-12-31"}},
		{"FY2026", "2026-01-01", "2026-12-31", "", []string{"FY2026|2026-01-01|2026-12-31"}},
		{"FY2026", "2026-01-01", "2026-12-31", "semester", []string{
			"S1 FY2026|2026-01-01|2026-06-30", "S2 FY2026|2026-07-01|2026-12-31"}},
		{"FY2026", "2026-01-01", "2026-12-31", "quarter", []string{
			"Q1 FY2026|2026-01-01|2026-03-31", "Q2 FY2026|2026-04-01|2026-06-30",
			"Q3 FY2026|2026-07-01|2026-09-30", "Q4 FY2026|2026-10-01|2026-12-31"}},
		// Esercizio a cavallo d'anno: i periodi seguono l'inizio, non l'anno solare.
		{"FY27", "2026-07-01", "2027-06-30", "quarter", []string{
			"Q1 FY27|2026-07-01|2026-09-30", "Q2 FY27|2026-10-01|2026-12-31",
			"Q3 FY27|2027-01-01|2027-03-31", "Q4 FY27|2027-04-01|2027-06-30"}},
		// L'ultimo periodo termina con l'esercizio anche se è più corto.
		{"FY2026", "2026-01-01", "2026-11-30", "quarter", []string{
			"Q1 FY2026|2026-01-01|2026-03-31", "Q2 FY2026|2026-04-01|2026-06-30",
			"Q3 FY2026|2026-07-01|2026-09-30", "Q4 FY2026|2026-10-01|2026-11-30"}},
		{"FY2026", "2026-11-01", "2027-01-15", "month", []string{
			"nov 2026|2026-11-01|2026-11-30", "dic 2026|2026-12-01|2026-12-31", "gen 2027|2027-01-01|2027-01-15"}},
	}
	for _, c := range cases {
		got := splitFiscalYear(c.name, day(c.start), day(c.end), c.granShort)
		var lines []string
		for i, p := range got {
			if p.Ordinal != i+1 {
				t.Errorf("%s/%s: ordinale %d alla posizione %d", c.name, c.granShort, p.Ordinal, i)
			}
			lines = append(lines, fmt.Sprintf("%s|%s|%s", p.Name, p.start.Format(time.DateOnly), p.end.Format(time.DateOnly)))
		}
		if strings.Join(lines, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s/%s:\n%s\natteso:\n%s", c.name, c.granShort, strings.Join(lines, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

func TestSplitFiscalYearCoversWithoutGaps(t *testing.T) {
	start, end := day("2026-02-10"), day("2027-03-20")
	for _, granShort := range []string{"semester", "quarter", "month"} {
		ps := splitFiscalYear("FY", start, end, granShort)
		if !ps[0].start.Equal(start) || !ps[len(ps)-1].end.Equal(end) {
			t.Errorf("%s: i periodi non coprono l'esercizio", granShort)
		}
		for i := 1; i < len(ps); i++ {
			if !ps[i].start.Equal(ps[i-1].end.AddDate(0, 0, 1)) {
				t.Errorf("%s: buco o sovrapposizione tra %s e %s", granShort, ps[i-1].Name, ps[i].Name)
			}
		}
	}
}

func node(id string, parent *string, kind, label string) *Node {
	return &Node{ID: id, ParentID: parent, Kind: kind, Label: label}
}

func TestForest(t *testing.T) {
	a, b := "A", "A"
	missing := "fuori-vista"
	nodes := []*Node{
		node("E", &a, "element", "alfa"),
		node("A", nil, "unit", "Beta"),
		node("Z", &b, "unit", "zeta"),
		node("B", nil, "unit", "alpha"),
		node("O", &missing, "unit", "Orfano"), // padre non visibile: radice della vista
		node("K", &a, "element", "Aaa"),
	}
	ordered, children := forest(nodes)

	var order []string
	for _, n := range ordered {
		order = append(order, fmt.Sprintf("%s:%d", n.ID, n.Depth))
	}
	// Radici per etichetta (senza maiuscole); sotto A prima le unità, poi gli elementi.
	want := "B:0 A:0 Z:1 K:1 E:1 O:0"
	if got := strings.Join(order, " "); got != want {
		t.Errorf("ordine = %s; atteso %s", got, want)
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	if byID["A"].Children != 3 || byID["B"].Children != 0 || byID["O"].Children != 0 {
		t.Errorf("numero di figli: A=%d B=%d O=%d", byID["A"].Children, byID["B"].Children, byID["O"].Children)
	}
	if len(children["A"]) != 3 || len(children["missing"]) != 0 {
		t.Errorf("children[A] = %d", len(children["A"]))
	}
}

func TestForestEmpty(t *testing.T) {
	ordered, children := forest(nil)
	if len(ordered) != 0 || len(children) != 0 {
		t.Errorf("forest(nil) = %v, %v", ordered, children)
	}
}

func TestAncestors(t *testing.T) {
	root, mid, leaf := "r", "m", "l"
	nodes := map[string]*Node{
		"r": {ID: root},
		"m": {ID: mid, ParentID: &root},
		"l": {ID: leaf, ParentID: &mid},
	}
	ids := func(ns []*Node) string {
		var s []string
		for _, n := range ns {
			s = append(s, n.ID)
		}
		return strings.Join(s, ">")
	}
	if got := ids(ancestors(nodes["l"], nodes)); got != "l>m>r" {
		t.Errorf("catena dal basso = %s", got)
	}
	if got := ids(nodes["m"].chainFrom(nodes)); got != "m>r" {
		t.Errorf("chainFrom = %s", got)
	}
	if got := ids(ancestors(nodes["r"], nodes)); got != "r" {
		t.Errorf("la radice ha solo sé stessa: %s", got)
	}
	if got := ancestors(nil, nodes); len(got) != 0 {
		t.Errorf("nodo nullo: %v", got)
	}
	// Padre non presente nella mappa (non visibile): la catena si ferma.
	ghost := "x"
	orphan := &Node{ID: "o", ParentID: &ghost}
	if got := ids(ancestors(orphan, nodes)); got != "o" {
		t.Errorf("padre assente: %s", got)
	}
}
