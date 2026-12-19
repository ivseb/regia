package identityrules

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

const (
	scopePrimaryUnit = "primary_unit"
	scopeOrg         = "org"
)

const adminPermsSQL = `array['*', 'tenant.admin', 'access.review', 'access.import']`

// Rule è una regola «gruppo IdP ⇒ ruolo» come la legge la pagina Identità aziendale.
type Rule struct {
	ID           string `json:"id"`
	IdPGroupID   string `json:"idp_group_id"`
	IdPGroupName string `json:"idp_group_name"`
	RoleID       string `json:"role_id"`
	RoleName     string `json:"role_name"`
	Scope        string `json:"scope"`
}

// RuleInput è la regola da creare o da provare. Un ambito «org» vale solo con ConfirmOrg.
type RuleInput struct {
	IdPGroupID string `json:"idp_group_id"`
	RoleID     string `json:"role_id"`
	Scope      string `json:"scope"`
	ConfirmOrg bool   `json:"confirm_org"`
}

// List elenca le regole.
func List(ctx context.Context, tx pgx.Tx) ([]Rule, error) {
	rows, err := tx.Query(ctx, `select mp.id::text, g.id::text, coalesce(nullif(g.display_name, ''), g.external_id),
		r.id::text, r.name, mp.scope
		from idp_group_mappings mp join idp_groups g on g.tenant_id = mp.tenant_id and g.id = mp.idp_group_id
		join roles r on r.tenant_id = mp.tenant_id and r.id = mp.role_id
		where mp.role_id is not null order by lower(coalesce(nullif(g.display_name, ''), g.external_id)), r.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rule{}
	for rows.Next() {
		var x Rule
		if err := rows.Scan(&x.ID, &x.IdPGroupID, &x.IdPGroupName, &x.RoleID, &x.RoleName, &x.Scope); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// RoleOption è un ruolo che si può dare per regola, con gli ambiti in cui vale.
type RoleOption struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

// RoleOptions elenca i ruoli che una regola può dare (mai quelli di amministrazione).
func RoleOptions(ctx context.Context, tx pgx.Tx) ([]RoleOption, error) {
	rows, err := tx.Query(ctx, `select id::text, name, scopes from roles
		where not permissions && `+adminPermsSQL+` and (scopes && array['org', 'unit']) order by name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoleOption{}
	for rows.Next() {
		var x RoleOption
		if err := rows.Scan(&x.ID, &x.Name, &x.Scopes); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// check verifica gruppo IdP, ruolo e ambito della regola. I ruoli di amministrazione non si danno
// per regola.
func check(ctx context.Context, tx pgx.Tx, in RuleInput) error {
	if in.Scope != scopePrimaryUnit && in.Scope != scopeOrg {
		return engine.InvalidCode("validation.idp_rule.scope", "scope", "ambito non valido")
	}
	if !engine.IsUUID(in.IdPGroupID) {
		return engine.ErrNotFound
	}
	if !engine.IsUUID(in.RoleID) {
		return engine.InvalidCode("validation.idp_rule.role", "role_id", "ruolo non valido")
	}
	var group, roleOK bool
	err := tx.QueryRow(ctx, `select exists (select from idp_groups where id = $1),
		exists (select from roles r where r.id = $2 and not r.permissions && `+adminPermsSQL+`
		  and (case when $3 = 'org' then 'org' else 'unit' end) = any(r.scopes))`, in.IdPGroupID, in.RoleID, in.Scope).Scan(&group, &roleOK)
	if err != nil {
		return err
	}
	if !group {
		return engine.ErrNotFound
	}
	if !roleOK {
		return engine.InvalidCode("validation.idp_rule.role", "role_id", "questo ruolo non si può dare per regola con questo ambito")
	}
	return nil
}

// Create salva la regola e riconcilia le persone del gruppo IdP.
func Create(ctx context.Context, tx pgx.Tx, a engine.Actor, in RuleInput) (string, error) {
	if !engine.ActsAsAdmin(a) {
		return "", engine.ErrForbidden
	}
	if err := check(ctx, tx, in); err != nil {
		return "", err
	}
	if in.Scope == scopeOrg && !in.ConfirmOrg {
		return "", engine.InvalidCode("validation.idp_rule.confirm_org", "confirm_org", "una regola sull'organizzazione si conferma esplicitamente")
	}
	var id string
	err := tx.QueryRow(ctx, `insert into idp_group_mappings (tenant_id, idp_group_id, role_id, scope, created_by)
		values (app_tenant(), $1, $2, $3, nullif($4, '')::uuid)
		on conflict (tenant_id, idp_group_id, role_id, scope) where role_id is not null do nothing returning id::text`,
		in.IdPGroupID, in.RoleID, in.Scope, a.MemberID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.idp_rule.duplicate", "role_id", "la regola c'è già")
	}
	if err != nil {
		return "", err
	}
	if err := syncGroup(ctx, tx, in.IdPGroupID); err != nil {
		return "", err
	}
	return id, record(ctx, tx, a, "idp.rule.create", "idp_group", in.IdPGroupID,
		map[string]any{"rule": id, "role_id": in.RoleID, "scope": in.Scope})
}

// Delete toglie la regola: gli incarichi che dava cadono, e solo quelli.
func Delete(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	if !engine.ActsAsAdmin(a) {
		return engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	var group, role, scope string
	err := tx.QueryRow(ctx, `delete from idp_group_mappings where id = $1 and role_id is not null
		returning idp_group_id::text, role_id::text, scope`, id).Scan(&group, &role, &scope)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := syncGroup(ctx, tx, group); err != nil {
		return err
	}
	return record(ctx, tx, a, "idp.rule.delete", "idp_group", group, map[string]any{"rule": id, "role_id": role, "scope": scope})
}

func syncGroup(ctx context.Context, tx pgx.Tx, idpGroupID string) error {
	rows, err := tx.Query(ctx, `select member_id::text from idp_group_members where idp_group_id = $1`, idpGroupID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	return Sync(ctx, tx, ids)
}

// Preview è l'effetto di una regola prima di salvarla.
type Preview struct {
	// People: chi riceverà il ruolo; Units: su quante unità diverse (solo per l'ambito «primary_unit»).
	People int `json:"people"`
	Units  int `json:"units"`
	// WithoutUnit: persone del gruppo senza unità principale, che non ricevono nulla.
	WithoutUnit int `json:"without_unit"`
	// Externals: persone esterne del gruppo, che non ricevono mai un ruolo.
	Externals    int      `json:"externals"`
	Names        []string `json:"names"`
	WithoutNames []string `json:"without_names"`
	NeedsConfirm bool     `json:"needs_confirm"`
}

const previewPeopleSQL = `with people as (
	select m.display_name, (select um.unit_id from unit_members um where um.member_id = m.id and um.is_primary
	  and (um.valid_to is null or um.valid_to >= current_date) limit 1) as unit_id
	from idp_group_members igm join members m on m.id = igm.member_id and m.status = 'active' and m.member_type = 'standard'
	where igm.idp_group_id = $1
) `

// PreviewRule conta chi riceverebbe il ruolo, senza scrivere nulla.
func PreviewRule(ctx context.Context, tx pgx.Tx, in RuleInput) (*Preview, error) {
	if err := check(ctx, tx, in); err != nil {
		return nil, err
	}
	out := &Preview{Names: []string{}, WithoutNames: []string{}, NeedsConfirm: in.Scope == scopeOrg}
	gets := `(unit_id is not null or $2 = 'org')`
	if err := tx.QueryRow(ctx, previewPeopleSQL+`select count(*) filter (where `+gets+`)::int,
		count(distinct unit_id) filter (where $2 = 'primary_unit')::int,
		count(*) filter (where not `+gets+`)::int,
		coalesce((array_agg(display_name order by display_name) filter (where `+gets+`))[1:5], '{}'),
		coalesce((array_agg(display_name order by display_name) filter (where not `+gets+`))[1:5], '{}')
		from people`, in.IdPGroupID, in.Scope).Scan(&out.People, &out.Units, &out.WithoutUnit, &out.Names, &out.WithoutNames); err != nil {
		return nil, err
	}
	err := tx.QueryRow(ctx, `select count(*)::int from idp_group_members igm join members m on m.id = igm.member_id
		where igm.idp_group_id = $1 and m.status = 'active' and m.member_type <> 'standard' and m.member_type <> 'service'`,
		in.IdPGroupID).Scan(&out.Externals)
	return out, err
}
