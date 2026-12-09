package changemodel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/i18n"
)

func init() {
	i18n.RegisterPhrases([][2]string{
		{"Il modello {key} non esiste.", "Model {key} does not exist."},
		{"Il modello {key} non è approvato (è in «{x}»).", "Model {key} is not approved (it is in “{x}”)."},
		{"Il modello {key} è scaduto il {x}.", "Model {key} expired on {x}."},
		{"Per il modello {key} è stata proposta la revoca: non vale finché il CAB non decide.", "Revocation of model {key} has been proposed: it does not apply until the CAB decides."},
		{"Il modello {key} non ha una condizione: non si può applicare.", "Model {key} has no condition: it cannot be applied."},
		{"Il change non rispetta la condizione del modello {key}: {x}.", "The change does not meet the condition of model {key}: {x}."},
		{"Il change non ha una finestra: il modello {key} vale solo {x}.", "The change has no window: model {key} only applies {x}."},
		{"La finestra del change cade fuori da quella del modello {key} ({x}).", "The change window falls outside that of model {key} ({x})."},
		{"Il change rispetta il modello {key}.", "The change meets model {key}."},
		{"Autorizzato dal modello standard {key}", "Authorized by standard model {key}"},
	})
}

// Check dice se un change può autorizzarsi con il modello: il modello è approvato, non scaduto e senza revoca
// proposta; la condizione è vera sui fatti del change; la finestra del change (at, l'inizio previsto) cade
// nella finestra del modello, se ne ha una. ok è falso con il perché in una frase («why», in italiano: per la
// lingua di chi legge si passa da i18n.Phrase). Un modello che non c'è dà ok falso, non un errore.
//
// facts sono i fatti del change e della sua applicazione, con le stesse chiavi delle condizioni (testo,
// numero, booleano o elenchi di questi). at è l'inizio della finestra del change; se zero, il change non ha
// una finestra.
func Check(ctx context.Context, tx pgx.Tx, modelKey string, facts map[string]any, at time.Time) (bool, string, error) {
	return CheckAt(ctx, tx, modelKey, facts, at, time.Now())
}

// CheckAt è Check con l'istante «adesso» indicato (per le prove).
func CheckAt(ctx context.Context, tx pgx.Tx, modelKey string, facts map[string]any, at, now time.Time) (bool, string, error) {
	id, err := ResolveModel(ctx, tx, modelKey)
	if noModel(err) {
		return false, fmt.Sprintf("Il modello %s non esiste.", strings.TrimSpace(modelKey)), nil
	}
	if err != nil {
		return false, "", err
	}
	var key, state, cat string
	if err := tx.QueryRow(ctx, `select coalesce(e.ref, ''), coalesce(o.name, ''), coalesce(o.category, '') from elements e
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id where e.id::text = $1`, id).Scan(&key, &state, &cat); err != nil {
		return false, "", err
	}
	d, err := readDefinition(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Sprintf("Il modello %s non ha una condizione: non si può applicare.", key), nil
	}
	if err != nil {
		return false, "", err
	}
	if cat != approvedCategory {
		return false, fmt.Sprintf("Il modello %s non è approvato (è in «%s»).", key, state), nil
	}
	if d.ValidUntil != nil && (*d.ValidUntil < now.Format(time.DateOnly) || (!at.IsZero() && *d.ValidUntil < at.Format(time.DateOnly))) {
		return false, fmt.Sprintf("Il modello %s è scaduto il %s.", key, dayIT(*d.ValidUntil)), nil
	}
	if d.RevokeProposedAt != nil {
		return false, fmt.Sprintf("Per il modello %s è stata proposta la revoca: non vale finché il CAB non decide.", key), nil
	}
	cond, err := engine.ParseCondition(d.Condition)
	if err != nil || cond.Empty() {
		return false, fmt.Sprintf("Il modello %s non ha una condizione: non si può applicare.", key), nil
	}
	if !cond.Eval(toFacts(facts)) {
		return false, fmt.Sprintf("Il change non rispetta la condizione del modello %s: %s.", key, cond.String()), nil
	}
	if d.Window != nil {
		if at.IsZero() {
			return false, fmt.Sprintf("Il change non ha una finestra: il modello %s vale solo %s.", key, d.Window.Text()), nil
		}
		if !d.Window.contains(at) {
			return false, fmt.Sprintf("La finestra del change cade fuori da quella del modello %s (%s).", key, d.Window.Text()), nil
		}
	}
	return true, fmt.Sprintf("Il change rispetta il modello %s.", key), nil
}

// toFacts porta una mappa di valori semplici nei fatti del linguaggio delle condizioni.
func toFacts(m map[string]any) engine.Facts {
	f := engine.Facts{}
	for k, v := range m {
		key := strings.ToLower(k)
		switch x := v.(type) {
		case nil:
		case []any:
			f.Set(key, x...)
		case []string:
			vals := make([]any, len(x))
			for i, s := range x {
				vals[i] = s
			}
			f.Set(key, vals...)
		case time.Time:
			f.Set(key, x.Format(time.DateOnly))
		case int32:
			f.Set(key, float64(x))
		case uint:
			f.Set(key, float64(x))
		default:
			f.Set(key, x)
		}
	}
	return f
}
