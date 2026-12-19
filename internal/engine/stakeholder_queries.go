package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ConfidentialHolderOK: su un elemento riservato il nuovo titolare deve già vedere la richiesta.
func ConfidentialHolderOK(ctx context.Context, tx pgx.Tx, elementID, memberID, groupID string) error {
	var root *string
	if err := tx.QueryRow(ctx, `select confidential_root_id::text from elements where id = $1`, elementID).Scan(&root); err != nil {
		return err
	}
	if root == nil {
		return nil
	}
	var ok bool
	var err error
	if memberID != "" {
		err = tx.QueryRow(ctx, `select conf_can_see($1::uuid, $2::uuid)`, *root, memberID).Scan(&ok)
	} else {
		err = tx.QueryRow(ctx, `select exists (select 1 from element_visibility where element_id = $1 and group_id::text = $2)
			or exists (select 1 from role_assignments where element_id = $1 and group_id::text = $2)`, *root, groupID).Scan(&ok)
	}
	if err != nil {
		return err
	}
	if !ok {
		return InvalidCode("validation.stakeholder_confidential", "member_id",
			"la richiesta ha l'accesso ristretto e chi hai scelto non la vede: aggiungilo prima in «Chi la vede»")
	}
	return nil
}

// RoleLosers elenca chi ha il ruolo e lo perderebbe sostituendolo con la persona o il gruppo indicati.
func RoleLosers(ctx context.Context, tx pgx.Tx, elementID, role, memberID, groupID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select coalesce(sh.member_id::text, sh.group_id::text) from role_assignments sh
		join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		where sh.element_id = $1 and r.key = $2 and (sh.member_id is not null or sh.group_id is not null)
		  and not (sh.member_id is not null and sh.member_id::text = $3)
		  and not (sh.group_id is not null and sh.group_id::text = $4)`, elementID, role, memberID, groupID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// IsTeamLeadOf: l'attore è il responsabile (manager_id) del team dell'elemento: work package o impatto.
func IsTeamLeadOf(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) (bool, error) {
	if !IsUUID(actor.MemberID) {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (
		select 1 from org_units t where t.kind = 'team' and t.manager_id = $2::uuid and t.id in (
			select team_id from ext_work_package where element_id = $1
			union all select team_id from ext_impact where element_id = $1))`, el.ID, actor.MemberID).Scan(&ok)
	return ok, err
}

// IsBodyPerson: l'attore presiede o fa parte di un organo (non archiviato) di quel tipo.
func IsBodyPerson(ctx context.Context, tx pgx.Tx, actor Actor, kind string) (bool, error) {
	if !IsUUID(actor.MemberID) {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (
		select 1 from governance_bodies b where b.kind = $1 and not b.archived
		  and (b.chair_id = $2::uuid or exists (select 1 from governance_body_members m
		       where m.tenant_id = b.tenant_id and m.body_id = b.id and m.member_id = $2::uuid)))`, kind, actor.MemberID).Scan(&ok)
	return ok, err
}

// StakeholderRoleChoice è un ruolo dell'organizzazione, per chiave e nome.
type StakeholderRoleChoice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ProjectRoleKey è un ruolo delle impostazioni dei progetti, con l'obbligo di coprirlo.
type ProjectRoleKey struct {
	Key      string
	Required bool
}

// ProjectRoles legge i ruoli delle impostazioni dei progetti, nell'ordine scelto.
func ProjectRoles(ctx context.Context, tx pgx.Tx) ([]ProjectRoleKey, error) {
	rows, err := tx.Query(ctx, `select r.key, pr.required from project_roles pr
		join roles r on r.tenant_id = pr.tenant_id and r.id = pr.role_id order by pr.ordinal, r.key`)
	if err != nil {
		return nil, err
	}
	var out []ProjectRoleKey
	var k string
	var req bool
	if _, err := pgx.ForEachRow(rows, []any{&k, &req}, func() error {
		out = append(out, ProjectRoleKey{Key: k, Required: req})
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// ApprovalPolicyRoles elenca i ruoli citati dalle politiche di approvazione attive del tipo.
func ApprovalPolicyRoles(ctx context.Context, tx pgx.Tx, typeID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select distinct r #>> '{}' from approval_policies p, jsonb_path_query(p.rules, 'lax $.**.role') r
		where p.type_id = $1 and p.active and jsonb_typeof(r) = 'string' order by 1`, typeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// StakeholderRoleChoices elenca i ruoli dell'organizzazione per nome.
func StakeholderRoleChoices(ctx context.Context, tx pgx.Tx) ([]StakeholderRoleChoice, error) {
	rows, err := tx.Query(ctx, `select key, name from roles where 'object' = any(scopes) order by name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[StakeholderRoleChoice])
}

// IsCustomType dice se il tipo di elemento è stato creato dall'organizzazione (non di sistema).
func IsCustomType(ctx context.Context, tx pgx.Tx, typeID string) (bool, error) {
	var custom bool
	err := tx.QueryRow(ctx, `select not is_system from element_types where id = $1`, typeID).Scan(&custom)
	return custom, err
}

// IsConfidential dice se l'elemento ha l'accesso ristretto.
func IsConfidential(ctx context.Context, tx pgx.Tx, elementID string) (bool, error) {
	var c bool
	err := tx.QueryRow(ctx, `select confidential_root_id is not null from elements where id = $1`, elementID).Scan(&c)
	return c, err
}

// GroupExists dice se esiste il gruppo con quell'identificativo.
func GroupExists(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from groups where id::text = $1)`, id).Scan(&ok)
	return ok, err
}
