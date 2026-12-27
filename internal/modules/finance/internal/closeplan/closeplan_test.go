package closeplan

import "testing"

func tree(policy string) []Node {
	return []Node{
		{ID: "root", Root: true, Policy: Return, Allocated: 100, Committed: 30},
		{ID: "it", Parent: "root", Policy: Return, Allocated: 60, Committed: 30},
		{ID: "dev", Parent: "it", Policy: policy, Allocated: 40, Committed: 30, OpenOrders: 5},
	}
}

func TestReturnedMoneyCountsOnce(t *testing.T) {
	p := Compute(tree(Return))
	if p.Return != 30 || p.Effects["dev"].Return != 10 || p.Effects["it"].Return != 30 || p.Attention != 1 {
		t.Fatalf("i 10 di dev salgono con i 20 di it e contano una volta: %+v %+v", p, p.Effects["it"])
	}
}

func TestLapsedMoneyLeavesEveryLevel(t *testing.T) {
	p := Compute(tree(Lapse))
	if p.Lapse != 10 || p.Return != 20 || p.Effects["root"].Lapse != 10 || len(p.Moves) != 4 {
		t.Fatalf("i 10 si perdono a ogni livello, i 20 di it tornano: %+v", p)
	}
}

func TestOverspentNodeReturnsNothing(t *testing.T) {
	nodes := tree(Return)
	nodes[2].Committed, nodes[1].Committed, nodes[0].Committed = 50, 50, 50
	p := Compute(nodes)
	if e := p.Effects["dev"]; e.Over != 10 || e.Return != 0 {
		t.Fatalf("dev supera di 10 il suo budget: %+v", e)
	}
}
