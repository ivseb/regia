// Package shares divide un importo in parti intere senza perdere né creare centesimi.
package shares

import (
	"math"
	"sort"
)

// Split divide total in parti intere secondo i pesi (resto ai più grandi).
func Split(total int64, w []float64) []int64 {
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

// ByAmount divide total in proporzione agli importi dati; se nessuno ha dato niente tocca tutto al primo.
func ByAmount(total int64, given []int64) []int64 {
	w, sum := make([]float64, len(given)), 0.0
	for i, g := range given {
		w[i] = float64(max(g, 0))
		sum += w[i]
	}
	if sum == 0 && len(w) > 0 {
		w[0] = 1
	}
	return Split(total, w)
}
