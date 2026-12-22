// Package processmap legge dal database ciò che serve alla mappa d'insieme dei processi:
// le versioni pubblicate, i tipi di valutazione, le politiche di approvazione e i nomi
// a cui le definizioni rimandano per chiave.
package processmap

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/processmap/internal/processmapsql"
)

// ProcessRow è un processo con la sua versione pubblicata.
type ProcessRow struct {
	Key, Name, TypeKey, TypeName, AppliesWhen string
	Version                                   int
	Definition                                []byte
}

// ReviewType è un tipo di valutazione con il team che la svolge.
type ReviewType struct {
	Name, Team, Scope string
	Mandatory         bool
	Archived          bool
}

// PolicyRow è una politica di approvazione attiva: tipo (vuoto se vale per tutti), fase e regole grezze.
type PolicyRow struct {
	TypeKey, Stage string
	Rules          []byte
}

// Unpublished è un processo che esiste ma non ha ancora una versione pubblicata.
type Unpublished struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	TypeName string `json:"type_name"`
}

// PublishedProcesses elenca i processi non archiviati con la versione pubblicata.
func PublishedProcesses(ctx context.Context, tx pgx.Tx) ([]ProcessRow, error) {
	rows, err := processmapsql.New(tx).PublishedProcesses(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ProcessRow, len(rows))
	for i, r := range rows {
		out[i] = ProcessRow{Key: r.Key, Name: r.Name, TypeKey: r.TypeKey, TypeName: r.TypeName, AppliesWhen: r.AppliesWhen,
			Version: int(r.Number), Definition: r.Definition}
	}
	return out, nil
}

// ReviewTypes legge i tipi di valutazione, indicizzati per chiave.
func ReviewTypes(ctx context.Context, tx pgx.Tx) (map[string]ReviewType, error) {
	rows, err := processmapsql.New(tx).ReviewTypes(ctx)
	if err != nil {
		return nil, err
	}
	reviews := map[string]ReviewType{}
	for _, r := range rows {
		reviews[r.Key] = ReviewType{Name: r.Name, Team: r.Team, Scope: r.Scope, Mandatory: r.Mandatory, Archived: r.Archived}
	}
	return reviews, nil
}

// BodyNames legge i nomi degli organi di governo, per identificativo.
func BodyNames(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := processmapsql.New(tx).BodyNames(ctx)
	if err != nil {
		return nil, err
	}
	bodyNames := map[string]string{}
	for _, r := range rows {
		bodyNames[r.ID] = r.Name
	}
	return bodyNames, nil
}

// ActivePolicies legge le politiche di approvazione attive delle fasi (non quelle interne, che iniziano con «@»).
func ActivePolicies(ctx context.Context, tx pgx.Tx) ([]PolicyRow, error) {
	rows, err := processmapsql.New(tx).ActivePolicies(ctx)
	if err != nil {
		return nil, err
	}
	var out []PolicyRow
	for _, r := range rows {
		out = append(out, PolicyRow{TypeKey: r.TypeKey, Stage: r.Stage, Rules: r.Rules})
	}
	return out, nil
}

// RoleNames legge i nomi dei ruoli dei portatori d'interesse, per chiave.
func RoleNames(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := processmapsql.New(tx).ObjectRoleNames(ctx)
	if err != nil {
		return nil, err
	}
	roleNames := map[string]string{}
	for _, r := range rows {
		if r.Key != nil {
			roleNames[*r.Key] = r.Name
		}
	}
	return roleNames, nil
}

// UnpublishedProcesses elenca i processi senza versione pubblicata.
func UnpublishedProcesses(ctx context.Context, tx pgx.Tx) ([]Unpublished, error) {
	rows, err := processmapsql.New(tx).UnpublishedProcesses(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Unpublished, len(rows))
	for i, r := range rows {
		out[i] = Unpublished(r)
	}
	return out, nil
}
