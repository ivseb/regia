package core

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/grc/internal/grcsql"
)

// ScopeName: chiave e nome del perimetro, per «Cosa cambia». Tutta l'organizzazione non ne ha
// (l'interfaccia scrive «a tutta l'organizzazione»); un perimetro sparito resta senza nome.
func ScopeName(ctx context.Context, tx pgx.Tx, scope, target string) (ref, name string) {
	q := grcsql.New(tx)
	switch scope {
	case "tenant", "":
		return "", ""
	case "legal_entity":
		if r, err := q.ScopeOrgUnit(ctx, target); err == nil {
			ref, name = r.Ref, r.Name
		}
	default:
		// Un riferimento nullo faceva fallire la lettura: il nome resta vuoto come il riferimento.
		if r, err := q.ScopeElement(ctx, target); err == nil && r.Ref != nil {
			ref, name = *r.Ref, r.Title
		}
	}
	return ref, name
}

// RequirementDecisions dà le decisioni di applicabilità in vigore di una norma, in JSON.
func RequirementDecisions(ctx context.Context, tx pgx.Tx, requirementID string) (json.RawMessage, error) {
	return grcsql.New(tx).RequirementDecisions(ctx, &requirementID)
}

// ControlDecisions dà le decisioni di applicabilità in vigore di un controllo (per id o riferimento), in JSON.
func ControlDecisions(ctx context.Context, tx pgx.Tx, controlRef string) (json.RawMessage, error) {
	return grcsql.New(tx).ControlDecisions(ctx, controlRef)
}

// RequirementLabel è il nome di una norma con il suo quadro normativo, per «Cosa cambia».
func RequirementLabel(ctx context.Context, tx pgx.Tx, requirementID string) (string, error) {
	return grcsql.New(tx).RequirementLabel(ctx, requirementID)
}

// ControlTitle è il titolo di un controllo indicato per id o riferimento.
func ControlTitle(ctx context.Context, tx pgx.Tx, controlRef string) (string, error) {
	return grcsql.New(tx).ControlTitle(ctx, controlRef)
}
