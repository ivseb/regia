package reach

import (
	"strings"
	"testing"
)

// Un dato che manca non deve arrivare al modello come un «no»: il consiglio direbbe al sicuro ciò che non si sa.
func TestFactsKeepUnknownApartFromClosed(t *testing.T) {
	const open = "in una parte aperta a Internet: "
	cases := []struct {
		name  string
		facts Facts
		want  []string
	}{
		{"nobody said", Facts{Unknown: true}, []string{"chi la raggiunge: non lo sappiamo\n", open + "non lo sappiamo"}},
		{"partly known", Facts{Reach: "internal", Unknown: true},
			[]string{"solo dalla rete interna; di almeno un'installazione non lo sappiamo", open + "non lo sappiamo"}},
		{"closed", Facts{Reach: "internal"}, []string{"chi la raggiunge: solo dalla rete interna\n", open + "no ·"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.facts.Problems = []Problem{{Name: "CVE-2022-22965"}}
			got := c.facts.text()
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("manca %q in:\n%s", w, got)
				}
			}
		})
	}
	known := Facts{Reach: "internet", Unknown: true, Problems: []Problem{{Open: true}}}
	if got := known.text(); !strings.Contains(got, open+"sì") {
		t.Errorf("un problema aperto a Internet resta tale:\n%s", got)
	}
}
