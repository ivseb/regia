// Package closeplan calcola che cosa succede ai soldi non usati di un periodo che si chiude: nodo per nodo, dal basso, tornano
// al nodo sopra, passano al periodo dopo o si perdono. Non legge e non scrive il database.
package closeplan

import (
	"cmp"
	"slices"
)

// Le regole di fine periodo; sono anche i tipi dei movimenti che ne nascono.
const (
	Return = "return"
	Carry  = "carry"
	Lapse  = "lapse"
)

// Node è un nodo dell'albero del budget. Parent è vuoto per chi non ne ha uno visibile; Committed comprende i figli, OpenOrders
// (gli ordini senza fattura dei lavori che attingono dal nodo) no.
type Node struct {
	ID, Parent, Policy   string
	Root, Element        bool
	Allocated, Committed int64
	OpenOrders           int64
	children             []*Node
	allocated            int64
}

// Effect è l'effetto della chiusura su un nodo. Remainder è quanto resta non usato e non diviso; Over quanto supera il budget.
type Effect struct{ Remainder, Return, Carry, Lapse, OpenOrders, Over int64 }

// Move è un movimento da scrivere: quanto esce dal nodo e perché (Return, Carry o Lapse).
type Move struct {
	Node, Kind string
	Amount     int64
}

// Plan è il calcolo completo. I totali contano una volta gli stessi soldi, anche se salendo passano da più livelli; Attention
// sono i nodi con ordini aperti o soldi oltre il budget, che la chiusura non tocca.
type Plan struct {
	Effects              map[string]*Effect
	Moves                []Move
	Return, Carry, Lapse int64
	Attention            int
}

// Compute calcola la chiusura dei nodi di un periodo.
func Compute(nodes []Node) *Plan {
	c := calc{plan: &Plan{Effects: map[string]*Effect{}}, byID: map[string]*Node{}}
	for i := range nodes {
		n := &nodes[i]
		n.allocated = n.Allocated
		c.byID[n.ID], c.plan.Effects[n.ID] = n, &Effect{OpenOrders: n.OpenOrders}
	}
	var tops []*Node
	for i := range nodes {
		if up := c.byID[nodes[i].Parent]; up != nil {
			up.children = append(up.children, &nodes[i])
		} else {
			tops = append(tops, &nodes[i])
		}
	}
	for _, n := range tops {
		c.visit(n)
		e := c.plan.Effects[n.ID]
		c.plan.Carry += e.Carry
		c.plan.Lapse += e.Lapse
		for _, k := range n.children {
			c.plan.Return += c.plan.Effects[k.ID].Return
		}
	}
	c.plan.Moves = moves(c.plan.Effects)
	return c.plan
}

type calc struct {
	plan *Plan
	byID map[string]*Node
}

// visit decide del nodo dopo i suoi figli: ciò che gli hanno restituito fa parte di ciò che gli resta.
func (c calc) visit(n *Node) {
	var kids, kidsCommitted int64
	for _, k := range n.children {
		c.visit(k)
		kids += k.allocated
		kidsCommitted += k.Committed
	}
	// I budget approvati che attingono direttamente da un'area sono impegnati sull'area: non tornano al nodo sopra.
	own := n.Committed
	if !n.Element {
		own = max(n.Committed-kidsCommitted, 0)
	}
	e, rem := c.plan.Effects[n.ID], n.allocated-kids-own
	e.Remainder, e.Over = max(rem, 0), max(-rem, 0)
	if e.OpenOrders > 0 || e.Over > 0 {
		c.plan.Attention++
	}
	if rem > 0 {
		c.settle(n, rem)
	}
}

// settle applica la regola del nodo a ciò che gli resta.
func (c calc) settle(n *Node, rem int64) {
	if n.Policy == Return {
		if !n.Root { // ciò che resta alla radice rimane nel budget del periodo
			n.allocated -= rem
			c.plan.Effects[n.ID].Return += rem
		}
		return
	}
	// I soldi lasciano il periodo: escono dal nodo e da tutti quelli sopra, che altrimenti resterebbero con un budget che
	// nessuno può più usare.
	for x := n; x != nil; x = c.byID[x.Parent] {
		x.allocated -= rem
		if n.Policy == Carry {
			c.plan.Effects[x.ID].Carry += rem
		} else {
			c.plan.Effects[x.ID].Lapse += rem
		}
	}
}

func moves(effects map[string]*Effect) []Move {
	var out []Move
	for id, e := range effects {
		for _, m := range []Move{{id, Return, e.Return}, {id, Carry, e.Carry}, {id, Lapse, e.Lapse}} {
			if m.Amount != 0 {
				out = append(out, m)
			}
		}
	}
	slices.SortFunc(out, func(a, b Move) int { return cmp.Or(cmp.Compare(a.Node, b.Node), cmp.Compare(a.Kind, b.Kind)) })
	return out
}
