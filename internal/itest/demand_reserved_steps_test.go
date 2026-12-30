//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// TestReservedStepsSayWhichGoesForward: a chi non può muovere la richiesta si dice quale passaggio la porta avanti.
func TestReservedStepsSayWhichGoesForward(t *testing.T) {
	e := newDpEnv(t, "fwdres")
	id, _ := openRequest(e)
	d := e.users["membro"].do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)
	var forward, others int
	for _, v := range d["reserved_transitions"].([]any) {
		if v.(map[string]any)["forward"] == true {
			forward++
		} else {
			others++
		}
	}
	if len(d["transitions"].([]any)) != 0 || forward == 0 || others == 0 {
		t.Fatal(d["transitions"], d["reserved_transitions"])
	}
}
