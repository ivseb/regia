package finance

import (
	"fmt"
	"strings"
	"testing"
)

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
