package knowledge

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// PageVersion è lo stato di versione di una pagina: quella corrente, quella approvata (se c'è) e se è controllata.
type PageVersion struct {
	Current    int  `json:"current"`
	Approved   *int `json:"approved"`
	Controlled bool `json:"controlled"`
}

// PageVersions legge lo stato di versione delle pagine indicate, per identificativo dell'elemento.
func PageVersions(ctx context.Context, tx pgx.Tx, elementIDs []string) (map[string]PageVersion, error) {
	rows, err := tx.Query(ctx, `select element_id::text, version, approved_version, controlled
        from kb_pages where element_id = any($1::uuid[])`, elementIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]PageVersion)
	for rows.Next() {
		var id string
		var v PageVersion
		if err := rows.Scan(&id, &v.Current, &v.Approved, &v.Controlled); err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, rows.Err()
}

// ProjectRoleHolder è chi ha un ruolo su un elemento: il nome del ruolo e della persona, del gruppo o dell'unità.
type ProjectRoleHolder struct{ Role, Who string }

// RoleHoldersOf elenca chi ha un ruolo sull'elemento, per ruolo e poi per nome.
func RoleHoldersOf(ctx context.Context, tx pgx.Tx, elementID string) ([]ProjectRoleHolder, error) {
	rows, err := tx.Query(ctx, `select r.name, coalesce(m.display_name, g.name, u.name, '')
		from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		left join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.org_unit_id
		where sh.element_id = $1 order by r.name, 2`, elementID)
	if err != nil {
		return nil, err
	}
	var out []ProjectRoleHolder
	for rows.Next() {
		var x ProjectRoleHolder
		if err := rows.Scan(&x.Role, &x.Who); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, x)
	}
	rows.Close()
	return out, rows.Err()
}
