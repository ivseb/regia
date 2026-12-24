package setup

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/setup/internal/setupsql"
)

// PilotCheck è un controllo della prova di avvio: un'espressione booleana su un modulo.
type PilotCheck struct {
	Key, Module, SQL string
	Required         bool
}

// PilotChecks elenca i controlli sull'organizzazione, ognuno con il modulo a cui serve.
func PilotChecks() []PilotCheck {
	return []PilotCheck{
		{"delegation", "", "not exists(select from setup_assignments where state<>'done')", true},
		{"teamReady", "work", `exists(select from org_units t join spaces s on s.id=t.space_id and not s.archived
 join members lead on lead.id=t.manager_id and lead.status='active'
 join unit_members tm on tm.unit_id=t.id join members m on m.id=tm.member_id and m.status='active'
 where t.kind='team' and not t.archived)`, true},
		{"discoveryCreators", "discovery", "exists(select from discovery_config d join members m on m.id=any(d.creators) and m.tenant_id=d.tenant_id where m.status='active' and m.member_type='standard')", false},
		{"documents", "knowledge", "exists(select from spaces s join members m on m.id=s.lead_id and m.status='active' where not s.archived and s.kind='knowledge')", true},
		{"apps", "architecture", "exists(select from ext_application)", false},
		{"framework", "grc", "exists(select from frameworks f join framework_versions v on v.framework_id=f.id where f.owner_tenant_id=app_tenant() and v.status='published')", false},
		{"connector", "devsecops", "exists(select from integrations where active and kind in ('github','gitlab','gitea'))", false},
		{"project", "projects", "exists(select from process_versions v join process_definitions d on d.id=v.process_id join element_types t on t.id=d.type_id where t.key='project' and v.status='published')", true},
	}
}

// Run esegue il controllo. L'espressione è un frammento di SQL scelto dall'elenco di PilotChecks: resta
// testuale perché ogni controllo ha una condizione diversa e sqlc non compone query a runtime.
func (c PilotCheck) Run(ctx context.Context, tx pgx.Tx) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, "select "+c.SQL).Scan(&ok)
	return ok, err
}

// ActiveStaffIDs elenca i membri attivi di tipo standard o richiedente che possono accedere.
func ActiveStaffIDs(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return setupsql.New(tx).ActiveStaffIDs(ctx)
}

// FirstOrgUnit cerca la prima unità organizzativa non archiviata (quella indicata, se unit non è vuoto);
// se non c'è torna pgx.ErrNoRows.
func FirstOrgUnit(ctx context.Context, tx pgx.Tx, unit string) (id, name string, err error) {
	r, err := setupsql.New(tx).FirstOrgUnit(ctx, unit)
	return r.ID, r.Name, err
}

// ActiveMemberLogin legge account, tipo e tenant di un membro attivo con accesso valido.
func ActiveMemberLogin(ctx context.Context, tx pgx.Tx, memberID string) (accountID, memberType, tenantID string, err error) {
	r, err := setupsql.New(tx).ActiveMemberLogin(ctx, memberID)
	return r.AccountID, r.MemberType, r.TenantID, err
}

// ProcessVersionDefinition legge la definizione del flusso di una versione di processo.
func ProcessVersionDefinition(ctx context.Context, tx pgx.Tx, versionID string) (engine.Workflow, error) {
	var flow engine.Workflow
	raw, err := setupsql.New(tx).ProcessVersionDefinition(ctx, versionID)
	if err != nil {
		return flow, err
	}
	return flow, json.Unmarshal(raw, &flow)
}
