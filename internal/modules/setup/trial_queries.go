package setup

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// PilotCheck è un controllo della prova di avvio: un'espressione booleana su un modulo.
type PilotCheck struct {
	Key, Module, SQL string
	Step             int
	Required         bool
}

// PilotChecks elenca i controlli sul tenant; con la sincronizzazione SCIM si aggiunge quello dei token.
func PilotChecks(scim bool) []PilotCheck {
	checks := []PilotCheck{
		{"delegation", "", "not exists(select from setup_assignments where state<>'done')", 4, true},
		{"teamReady", "work", `exists(select from org_units t join spaces s on s.id=t.space_id and not s.archived
 join members lead on lead.id=t.manager_id and lead.status='active'
 join unit_members tm on tm.unit_id=t.id join members m on m.id=tm.member_id and m.status='active'
 where t.kind='team' and not t.archived)`, 2, true},
		{"discoveryCreators", "discovery", "exists(select from discovery_config d join members m on m.id=any(d.creators) and m.tenant_id=d.tenant_id where m.status='active' and m.member_type='standard')", 3, false},
		{"documents", "knowledge", "exists(select from spaces s join members m on m.id=s.lead_id and m.status='active' where not s.archived and s.kind='knowledge')", 3, true},
		{"apps", "architecture", "exists(select from ext_application)", 3, false},
		{"framework", "grc", "exists(select from frameworks f join framework_versions v on v.framework_id=f.id where f.owner_tenant_id=app_tenant() and v.status='published')", 3, false},
		{"connector", "devsecops", "exists(select from integrations where active and kind in ('github','gitlab','gitea'))", 3, false},
		{"project", "projects", "exists(select from process_versions v join process_definitions d on d.id=v.process_id join element_types t on t.id=d.type_id where t.key='project' and v.status='published')", 3, true},
	}
	if scim {
		checks = append(checks, PilotCheck{"sync", "", "exists(select from scim_tokens where revoked_at is null)", 2, true})
	}
	return checks
}

// Run esegue il controllo.
func (c PilotCheck) Run(ctx context.Context, tx pgx.Tx) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, "select "+c.SQL).Scan(&ok)
	return ok, err
}

// ActiveStaffIDs elenca i membri attivi di tipo standard o richiedente che possono accedere.
func ActiveStaffIDs(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select id::text from members where status='active' and member_type in ('standard','requester')
 and account_id is not null and (access_until is null or access_until>now())`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// FirstOrgUnit cerca la prima unità organizzativa non archiviata (quella indicata, se unit non è vuoto);
// se non c'è torna pgx.ErrNoRows.
func FirstOrgUnit(ctx context.Context, tx pgx.Tx, unit string) (id, name string, err error) {
	err = tx.QueryRow(ctx, "select id::text,name from org_units where not archived and ($1='' or id::text=$1) order by name,id limit 1", unit).Scan(&id, &name)
	return id, name, err
}

// ActiveMemberLogin legge account, tipo e tenant di un membro attivo con accesso valido.
func ActiveMemberLogin(ctx context.Context, tx pgx.Tx, memberID string) (accountID, memberType, tenantID string, err error) {
	err = tx.QueryRow(ctx, "select account_id::text, member_type, tenant_id::text from members where id=$1 and status='active' and (access_until is null or access_until>now())", memberID).Scan(&accountID, &memberType, &tenantID)
	return accountID, memberType, tenantID, err
}

// ProcessVersionDefinition legge la definizione del flusso di una versione di processo.
func ProcessVersionDefinition(ctx context.Context, tx pgx.Tx, versionID string) (engine.Workflow, error) {
	var flow engine.Workflow
	err := tx.QueryRow(ctx, "select definition from process_versions where id=$1", versionID).Scan(&flow)
	return flow, err
}
