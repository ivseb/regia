package sandbox

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/sandbox/internal/sandboxsql"
)

// Copia della configurazione tra due organizzazioni vere («Come un'altra mia organizzazione» in «Inizia da qui»).
//
// Parte dalle stesse tabelle dell'ambiente di prova e aggiunge ciò che la prova non porta perché lì non serve: divisioni e
// team, impostazioni di progetti, sicurezza e documenti, deroghe, calendari. L'arrivo è un'organizzazione senza lavoro, che
// però ha già le voci di partenza: si tolgono e si mettono quelle dell'origine. Restano fuori persone, permessi, lavoro,
// budget e collegamenti esterni. Le norme sono righe di ogni organizzazione: le riporta chi chiama, dalla libreria.

// organizationSpecs sostituisce le voci di copyTables che tra due organizzazioni vere si copiano in un altro modo.
var organizationSpecs = map[string]copySpec{
	"spaces": {table: "spaces", where: "true", patch: `'{"lead_id": null, "next_number": 1, "next_aux_number": 1}'::jsonb`},
	// L'azienda è una sola per organizzazione e dell'arrivo si tiene la sua; i programmi sono lavoro, non struttura.
	"org_units": {table: "org_units", where: "kind <> 'program'",
		patch:      `'{"manager_id": null, "member_role_id": null, "triage_id": null}'::jsonb`,
		clearWhere: "kind <> 'company'"},
}

// organizationTables sono le tabelle copiate in più rispetto alla prova; l'ordine rispetta le chiavi esterne.
var organizationTables = []copySpec{
	{table: "governance_body_groups", where: "true"},
	{table: "project_roles", where: "true"},
	{table: "role_incompatibilities", where: "true"},
	{table: "responsibility_rules", where: "true"},
	{table: "separation_settings", where: "true"},
	{table: "demand_settings", where: "true"},
	{table: "project_settings", where: "true"},
	{table: "plan_templates", where: "true"},
	{table: "document_plan_settings", where: "true"},
	{table: "document_plan_rows", where: "true"},
	{table: "kb_templates", where: "true"},
	{table: "requirement_settings", where: "true"},
	{table: "criticality_labels", where: "true"},
	{table: "waiver_classes", where: "true"},
	{table: "vuln_policy", where: "true"},
	{table: "sectest_settings", where: "true"},
	{table: "sectest_cadence", where: "true"},
	{table: "devsecops_release_settings", where: "true"},
	{table: "change_settings", where: "true"},
	{table: "testing_settings", where: "true"},
	{table: "continuity_settings", where: "true"},
	{table: "risk_matrices", where: "true"},
	{table: "incident_schemes", where: "true"},
	{table: "tenant_regulations", where: "true"},
	{table: "cost_categories", where: "true"},
	{table: "finance_settings", where: "true", patch: `'{"portfolio_fiscal_year_id": null}'::jsonb`},
	{table: "indicators", where: "true"},
	{table: "work_calendars", where: "true"},
	{table: "work_calendar_days", where: "true"},
	{table: "portal_settings", where: "true"},
	{table: "portal_entries", where: "true"},
	{table: "setup_applied_models", where: "true"},
}

// CopyOrganization sostituisce la configurazione di partenza di to con quella di from. to non deve avere lavoro dentro: lo
// controlla chi chiama. La transazione finisce legata a to.
func CopyOrganization(ctx context.Context, tx pgx.Tx, from, to, adminMember string) error {
	specs := organizationCopySpecs()
	remap, err := organizationRemap(ctx, tx, from, to, adminMember)
	if err != nil {
		return err
	}
	if err := clearOrganization(ctx, tx, specs); err != nil {
		return err
	}
	for _, spec := range specs {
		switch {
		case spec.table == "scorecards":
			err = copyPublishedScorecards(ctx, tx, from, to, remap)
		case appendOnlyTables[spec.table]:
			err = copyAppendOnly(ctx, tx, from, to, spec, remap)
		default:
			err = copyTable(ctx, tx, from, to, spec, remap, spec.table == "org_units")
		}
		if err != nil {
			return err
		}
	}
	if err := copySharedRoles(ctx, tx, from, to); err != nil {
		return err
	}
	return BindTo(ctx, tx, to)
}

func organizationCopySpecs() []copySpec {
	specs := slices.Clone(copyTables)
	for i, s := range specs {
		if own, ok := organizationSpecs[s.table]; ok {
			specs[i] = own
		}
	}
	return append(specs, organizationTables...)
}

// organizationRemap aggiunge alle sostituzioni della prova le righe che le due organizzazioni hanno con un altro id: ruoli,
// azienda e tipi, che non si possono cancellare se hanno una scheda di valutazione pubblicata. Si abbinano per chiave.
func organizationRemap(ctx context.Context, tx pgx.Tx, from, to, adminMember string) (Remapper, error) {
	remap, err := copyRemap(ctx, tx, from, to, adminMember)
	if err != nil {
		return nil, err
	}
	kept, err := sandboxsql.New(tx).ListKeptRows(ctx) // legata a to da copyRemap
	if err != nil {
		return nil, err
	}
	if err := BindTo(ctx, tx, from); err != nil {
		return nil, err
	}
	source, err := sandboxsql.New(tx).ListKeptRows(ctx)
	if err != nil {
		return nil, err
	}
	byKey := map[string]string{}
	for _, r := range kept {
		byKey[r.Kind+"/"+r.Key] = r.ID
	}
	for _, r := range source {
		if id, ok := byKey[r.Kind+"/"+r.Key]; ok {
			remap[r.ID] = id
		}
	}
	return remap, BindTo(ctx, tx, to)
}

// clearOrganization toglie le voci di partenza dell'organizzazione legata alla transazione.
func clearOrganization(ctx context.Context, tx pgx.Tx, specs []copySpec) error {
	if err := sandboxsql.New(tx).ClearScorecardTypeStates(ctx); err != nil {
		return err
	}
	return clearTables(ctx, tx, specs)
}
