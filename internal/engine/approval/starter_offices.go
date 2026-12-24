package approval

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval/internal/policysql"
)

// Le politiche di partenza chiedono firme a comitati e uffici (CAB, comitato investimenti, PMO, comitato rischi) che non
// ogni organizzazione ha. Un'organizzazione nasce con la forma semplice, dove decide chi è responsabile dell'elemento;
// ApplyStarterPolicy porta quella completa quando qualcuno sceglie un modo di lavorare che la prevede.

// officeRoles sono i ruoli delle politiche di partenza che stanno per un ufficio e non per chi segue l'elemento.
var officeRoles = []string{"pmo", "risk_committee"}

func signsForOffice(a Approver) bool { return a.Body != "" || slices.Contains(officeRoles, a.Role) }

// WithoutOffices toglie dalle regole le firme di comitati e uffici. Una regola rimasta senza firme cade, e la precedente
// prende i suoi casi se era l'ultima; se non ne resta nessuna decide fallback.
func WithoutOffices(rules []Rule, fallback Approver) []Rule {
	out := make([]Rule, 0, len(rules))
	lastFell := false
	for _, r := range rules {
		steps := make([]Step, 0, len(r.Steps))
		for _, st := range r.Steps {
			st.Approvers = slices.DeleteFunc(slices.Clone(st.Approvers), signsForOffice)
			if len(st.Approvers) > 0 {
				steps = append(steps, st)
			}
		}
		if lastFell = len(steps) == 0 && len(r.Steps) > 0; lastFell {
			continue
		}
		r.Steps = steps
		out = append(out, r)
	}
	if len(out) == 0 {
		return []Rule{{Steps: []Step{{Approvers: []Approver{fallback}}}}}
	}
	if lastFell {
		out[len(out)-1].When = When{}
	}
	// Soglie che portano tutte alle stesse firme dell'ultima regola non dicono più niente.
	for n := len(out); n > 1 && reflect.DeepEqual(out[n-1].When, When{}) && reflect.DeepEqual(out[n-2].Steps, out[n-1].Steps); n-- {
		out = slices.Delete(out, n-2, n-1)
	}
	return out
}

// SimpleStarterPolicy è la politica di partenza, nel formato in cui si salva, senza le firme di comitati e uffici.
func SimpleStarterPolicy(full []byte, fallback Approver) ([]byte, error) {
	var p Policy
	if err := json.Unmarshal(full, &p); err != nil {
		return nil, err
	}
	p.Rules = WithoutOffices(p.Rules, fallback)
	return json.Marshal(p)
}

// ApplyStarterPolicy porta la politica di una fase dalla forma semplice a quella completa e dice se l'ha fatto. Una
// politica che qualcuno ha cambiato resta com'è; quella portata qui conta ancora come di partenza, perché i modelli la
// possano adattare.
func ApplyStarterPolicy(ctx context.Context, tx pgx.Tx, stage string, full []byte, fallback Approver) (bool, error) {
	simple, err := SimpleStarterPolicy(full, fallback)
	if err != nil {
		return false, err
	}
	n, err := policysql.New(tx).ReplaceUntouchedPolicyRules(ctx, policysql.ReplaceUntouchedPolicyRulesParams{Stage: stage, Rules: full, Untouched: simple})
	return n > 0, err
}
