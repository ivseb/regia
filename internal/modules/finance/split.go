package finance

import (
	"math"
	"sort"
)

// splitProportional divide total in parti intere secondo i pesi (resto ai più grandi).
func splitProportional(total int64, w []float64) []int64 {
	sum := 0.0
	for _, x := range w {
		sum += x
	}
	out := make([]int64, len(w))
	if sum <= 0 || total <= 0 {
		return out
	}
	type rem struct {
		i int
		f float64
	}
	left := total
	rems := make([]rem, len(w))
	for i, x := range w {
		v := float64(total) * x / sum
		out[i] = int64(math.Floor(v))
		left -= out[i]
		rems[i] = rem{i, v - math.Floor(v)}
	}
	sort.SliceStable(rems, func(a, b int) bool { return rems[a].f > rems[b].f })
	for k := 0; left > 0 && k < len(rems); k++ {
		out[rems[k].i]++
		left--
	}
	return out
}
