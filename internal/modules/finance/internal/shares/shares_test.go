package shares

import "testing"

func sumOf(v []int64) (s int64) {
	for _, x := range v {
		s += x
	}
	return s
}

func TestSplit(t *testing.T) {
	cases := []struct {
		name  string
		total int64
		w     []float64
		want  []int64
	}{
		{"pesi uguali, il resto al primo", 100, []float64{1, 1, 1}, []int64{34, 33, 33}},
		{"il resto va ai decimali più grandi", 10, []float64{1, 2, 3}, []int64{2, 3, 5}},
		{"divisione esatta", 1000, []float64{1, 1}, []int64{500, 500}},
		{"un solo peso", 777, []float64{4}, []int64{777}},
		{"peso zero resta a zero", 90, []float64{0, 1, 2}, []int64{0, 30, 60}},
		{"totale zero", 0, []float64{1, 1}, []int64{0, 0}},
		{"totale negativo", -50, []float64{1, 1}, []int64{0, 0}},
		{"pesi tutti zero", 100, []float64{0, 0}, []int64{0, 0}},
		{"pesi negativi che sommano a zero", 100, []float64{1, -1}, []int64{0, 0}},
		{"nessun peso", 100, nil, []int64{}},
	}
	for _, c := range cases {
		got := Split(c.total, c.w)
		if len(got) != len(c.want) {
			t.Errorf("%s: %v; atteso %v", c.name, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: %v; atteso %v", c.name, got, c.want)
				break
			}
		}
	}
}

// Qualunque siano i pesi, la somma delle parti è il totale: nessun centesimo si perde.
func TestSplitKeepsTotal(t *testing.T) {
	weights := [][]float64{{1, 1, 1}, {3, 7, 11, 13}, {0.1, 0.2, 0.3}, {1, 1, 1, 1, 1, 1, 1}, {1e-3, 1, 1e3}}
	for _, total := range []int64{1, 7, 99, 100, 12345, 99999999} {
		for _, w := range weights {
			if got := sumOf(Split(total, w)); got != total {
				t.Errorf("total %d, pesi %v: somma %d", total, w, got)
			}
		}
	}
}

func TestByAmount(t *testing.T) {
	if got := ByAmount(10, []int64{30, 10}); got[0] != 8 || got[1] != 2 {
		t.Errorf("in proporzione: %v", got)
	}
	if got := ByAmount(10, []int64{0, -5}); got[0] != 10 || got[1] != 0 {
		t.Errorf("senza importi tocca al primo: %v", got)
	}
}
