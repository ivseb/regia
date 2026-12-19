// Package processmap legge dal database ciò che serve alla mappa d'insieme dei processi:
// le versioni pubblicate, i tipi di valutazione, le politiche di approvazione e i nomi
// a cui le definizioni rimandano per chiave.
package processmap

import (
	"context"

	"github.com/jackc/pgx/v5"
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
	rows, err := tx.Query(ctx, `select p.key, p.name, et.key, et.name, p.applies_when, v.number, v.definition
		from process_definitions p
		join process_versions v on v.process_id = p.id and v.status = 'published'
		join element_types et on et.id = p.type_id
		where not p.archived order by et.name, p.priority, p.key`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ProcessRow, error) {
		var m ProcessRow
		err := r.Scan(&m.Key, &m.Name, &m.TypeKey, &m.TypeName, &m.AppliesWhen, &m.Version, &m.Definition)
		return m, err
	})
}

// ReviewTypes legge i tipi di valutazione, indicizzati per chiave.
func ReviewTypes(ctx context.Context, tx pgx.Tx) (map[string]ReviewType, error) {
	rr, err := tx.Query(ctx, `select t.key, t.name, rt.name, t.scope, t.mandatory, t.archived
		from review_types t join review_teams rt on rt.id = t.team_id`)
	if err != nil {
		return nil, err
	}
	reviews := map[string]ReviewType{}
	var key string
	var rv ReviewType
	if _, err := pgx.ForEachRow(rr, []any{&key, &rv.Name, &rv.Team, &rv.Scope, &rv.Mandatory, &rv.Archived}, func() error {
		reviews[key] = rv
		return nil
	}); err != nil {
		return nil, err
	}
	return reviews, nil
}

// BodyNames legge i nomi degli organi di governo, per identificativo.
func BodyNames(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	bodyNames := map[string]string{}
	br, err := tx.Query(ctx, `select id::text, name from governance_bodies`)
	if err != nil {
		return nil, err
	}
	var bid, bname string
	if _, err := pgx.ForEachRow(br, []any{&bid, &bname}, func() error { bodyNames[bid] = bname; return nil }); err != nil {
		return nil, err
	}
	return bodyNames, nil
}

// ActivePolicies legge le politiche di approvazione attive delle fasi (non quelle interne, che iniziano con «@»).
func ActivePolicies(ctx context.Context, tx pgx.Tx) ([]PolicyRow, error) {
	pr, err := tx.Query(ctx, `select coalesce(t.key, ''), a.stage, a.rules from approval_policies a
		left join element_types t on t.id = a.type_id where a.active and a.stage not like '@%' order by a.name`)
	if err != nil {
		return nil, err
	}
	var out []PolicyRow
	var row PolicyRow
	if _, err := pgx.ForEachRow(pr, []any{&row.TypeKey, &row.Stage, &row.Rules}, func() error {
		out = append(out, PolicyRow{TypeKey: row.TypeKey, Stage: row.Stage, Rules: append([]byte(nil), row.Rules...)})
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// RoleNames legge i nomi dei ruoli dei portatori d'interesse, per chiave.
func RoleNames(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	roleNames := map[string]string{}
	sr, err := tx.Query(ctx, `select key, name from roles where 'object' = any(scopes)`)
	if err != nil {
		return nil, err
	}
	var rk, rn string
	if _, err := pgx.ForEachRow(sr, []any{&rk, &rn}, func() error { roleNames[rk] = rn; return nil }); err != nil {
		return nil, err
	}
	return roleNames, nil
}

// UnpublishedProcesses elenca i processi senza versione pubblicata.
func UnpublishedProcesses(ctx context.Context, tx pgx.Tx) ([]Unpublished, error) {
	ur, err := tx.Query(ctx, `select p.key, p.name, et.name from process_definitions p join element_types et on et.id = p.type_id
		where not p.archived and not exists (select 1 from process_versions v where v.process_id = p.id and v.status = 'published')
		order by et.name, p.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(ur, pgx.RowToStructByPos[Unpublished])
}
