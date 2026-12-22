package element

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/fields"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/visibility"
)

// CreateInput descrive un nuovo elemento.
type CreateInput struct {
	SpaceKey   string
	TypeKey    string
	Title      string
	BodyText   string
	Fields     map[string]any
	AssigneeID string
	ParentID   string
	// DeferStart: il modulo scrive prima i suoi dati e poi chiama StartProcess, così la
	// scelta del processo e le regole di creazione vedono tutti i fatti.
	DeferStart bool
}

// CheckNewTitle ripulisce il titolo di un elemento nuovo e ne controlla presenza e lunghezza.
func CheckNewTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" {
		return "", core.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if len(title) > 500 {
		return "", core.TooLong("title", 500, "titolo troppo lungo (massimo 500 caratteri)")
	}
	return title, nil
}

// InitialStateID dà lo stato iniziale del workflow del tipo (nessuno se il tipo non ha un workflow).
func InitialStateID(t *core.TypeInfo) (*string, error) {
	if t.Workflow.Initial == "" {
		return nil, nil
	}
	st, ok := t.State(t.Workflow.Initial)
	if !ok {
		return nil, fmt.Errorf("workflow del tipo %s: stato iniziale %q inesistente", t.Key, t.Workflow.Initial)
	}
	return &st.ID, nil
}

// WithRuleAudit aggiunge all'audit di una modifica la regola che l'ha fatta, se c'è.
func WithRuleAudit(ctx context.Context, p map[string]any) map[string]any {
	if o := fields.OriginOf(ctx); o != "" {
		p["origin"] = o
	}
	if run, ok := RunOf(ctx); ok {
		p["rule"] = run.Rule.Key
		p["rule_version"] = run.Version
		if run.ProcessID != "" {
			p["process_id"] = run.ProcessID
		}
	}
	return p
}

// WritesElement: WritesOn per un elemento di cui si conosce solo l'id.
func WritesElement(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (bool, error) {
	if actor.Has("element.write") {
		return true, nil
	}
	if len(actor.Units["element.write"]) == 0 || !config.IsUUID(elementID) {
		return false, nil
	}
	row, err := elementsql.New(tx).ElementUnitAccess(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil && visibility.WritesOn(actor, row.UnitID, row.SharedWrite), err
}

// Keys elenca le chiavi di una mappa, in ordine non definito.
func Keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
