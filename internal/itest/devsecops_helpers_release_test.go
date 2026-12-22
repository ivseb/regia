//go:build devtools

// Tabelle e aiuti condivisi dalle prove di regressione dei rilasci DevSecOps.

package itest

import (
	"encoding/json"
	"strings"
	"testing"
)

// dsoReleaseRegressionCall è una chiamata pronta: i dati sono già stati preparati con il ruolo vero.
type dsoReleaseRegressionCall struct {
	method, path string
	body         any
	// foreignBody sostituisce il corpo nella prova di isolamento (per esempio con un elemento che esiste nell'altra organizzazione).
	foreignBody any
	// allowed ha il permesso; denied è della stessa organizzazione e non ce l'ha; foreign ha lo stesso ruolo di allowed in un'altra organizzazione.
	allowed, denied, foreign *user
	wantOK, wantDenied       int
	wantForeign              int
	// tables sono le tabelle dell'organizzazione A che un diniego non deve cambiare.
	tables []string
	// effect rilegge il dato dopo la chiamata riuscita e fallisce se l'effetto non si vede.
	effect func(t *testing.T, resp rawResp)
	// observe è la lettura via API, come chi può leggere, confrontata prima e dopo un diniego.
	observe func() string
	// noLeak: testi che nella risposta a chi non deve vedere non possono comparire.
	noLeak []string
	// foreignOwnOrg: la rotta non ha identificativi (vale per l'organizzazione di chi chiama): la chiamata dell'altra
	// organizzazione riesce a casa sua e deve lasciare intatta la prima.
	foreignOwnOrg bool
}

type dsoReleaseRegressionCase struct {
	route   string
	prepare func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall
}

func (c dsoReleaseRegressionCall) run(e *dsoReleaseRegressionEnv, who *user) rawResp {
	if who == c.foreign && c.foreignBody != nil {
		return who.doRaw(c.method, c.path, c.foreignBody)
	}
	return who.doRaw(c.method, c.path, c.body)
}

func (c dsoReleaseRegressionCall) snapshot(e *dsoReleaseRegressionEnv) string {
	s := e.tableDump(e.a, c.tables...)
	if c.observe != nil {
		s += c.observe()
	}
	return s
}

// dsoReleaseRegressionJSON legge un valore annidato (chiavi separate da punti, numeri per le liste) da un corpo JSON.
func dsoReleaseRegressionJSON(t *testing.T, body, path string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("risposta non JSON: %v: %s", err, body)
	}
	for _, k := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			v = x[k]
		default:
			return nil
		}
	}
	return v
}
