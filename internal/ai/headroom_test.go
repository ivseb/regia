package ai

import "testing"

// Il ragionamento conta nei token di uscita: le richieste brevi hanno un margine, quelle
// approfondite uno più largo, senza superare il tetto delle chiamate senza streaming. Un modello
// della rete interna ha il doppio.
func TestThinkingHeadroom(t *testing.T) {
	for _, c := range []struct {
		in          int
		deep, local bool
		want        int
	}{
		{0, true, false, 0},
		{2000, false, false, 4000},
		{2000, true, false, 10000},
		{8000, false, false, 10000},
		{8000, true, false, 16000},
		{16000, true, false, 16000},
		{2000, false, true, 6000},
		{8000, true, true, 24000},
		{20000, true, true, 32000},
	} {
		if got := thinkingHeadroom(c.in, c.deep, c.local); got != c.want {
			t.Errorf("thinkingHeadroom(%d, %v, %v) = %d, voluto %d", c.in, c.deep, c.local, got, c.want)
		}
	}
}
