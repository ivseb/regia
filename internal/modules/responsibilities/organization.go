// Package responsibilities legge e scrive ciò che serve alla pagina «Responsabilità»: le regole di governo
// dell'organizzazione, la lista dei riesami in sospeso dell'amministratore e la fotografia di gruppi, organi,
// firmatari nominativi e incarichi coperti da meno di due persone.
package responsibilities

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/responsibilities/internal/responsibilitiessql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Organization dà in JSON la fotografia delle responsabilità dell'organizzazione vista dal membro (per segnare
// i riesami che ha aperto lui).
func Organization(ctx context.Context, tx pgx.Tx, memberID string) (json.RawMessage, error) {
	data, err := responsibilitiessql.New(tx).Organization(ctx, memberID)
	return json.RawMessage(data), err
}

// SaveRules scrive le regole se la revisione coincide con quella in vigore (0 per la prima volta); dice quante
// righe sono cambiate (0 se le regole sono già cambiate).
func SaveRules(ctx context.Context, tx pgx.Tx, rules rbac.Rules, revision int) (int64, error) {
	raw, err := json.Marshal(rules)
	if err != nil {
		return 0, err
	}
	rev, err := sqlval.Int32(revision)
	if err != nil {
		return 0, err
	}
	return responsibilitiessql.New(tx).SaveRules(ctx, responsibilitiessql.SaveRulesParams{Rules: raw, Revision: rev})
}

// ReviewDone segna come riesaminata una voce ancora aperta, purché la riesamini una persona diversa da chi
// l'ha aperta; dice quante righe sono cambiate.
func ReviewDone(ctx context.Context, tx pgx.Tx, memberID, note, id string) (int64, error) {
	return responsibilitiessql.New(tx).ReviewDone(ctx, responsibilitiessql.ReviewDoneParams{MemberID: memberID, Note: note, ID: id})
}

// ApplyOperatingModelRoles aggiunge gli incarichi del modello operativo, privi di permessi, senza alterare
// nomine o denominazioni personalizzate.
func ApplyOperatingModelRoles(ctx context.Context, tx pgx.Tx) error {
	q := responsibilitiessql.New(tx)
	if err := q.InsertOperatingModelRoles(ctx); err != nil {
		return err
	}
	return q.RenameOperatingModelRoles(ctx)
}
