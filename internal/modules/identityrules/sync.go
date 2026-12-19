// Package identityrules lega l'identità aziendale agli incarichi: l'IdP decide identità, stato, unità
// principale e gruppi; Regia decide ruoli, incarichi manuali, organi e sostituzioni. Qui stanno
// l'unità principale che arriva dal reparto dell'IdP (con la coda «da collocare»), le regole
// «gruppo IdP ⇒ ruolo sull'unità principale o sull'organizzazione» e la conferma degli incarichi
// manuali di chi cambia unità.
package identityrules

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// Sync ricalcola unità principale e incarichi da regola delle persone indicate. Si registra come
// admin.MemberSyncFunc e gira dentro la transazione che ha cambiato reparto, gruppi o regole.
func Sync(ctx context.Context, tx pgx.Tx, memberIDs []string) error {
	seen := map[string]bool{}
	for _, id := range memberIDs {
		if seen[id] || !engine.IsUUID(id) {
			continue
		}
		seen[id] = true
		if err := syncMember(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

func syncMember(ctx context.Context, tx pgx.Tx, memberID string) error {
	var status, memberType, dept string
	err := tx.QueryRow(ctx, `select status, member_type, btrim(coalesce(idp_department, '')) from members
		where id = $1 and status <> 'anonymized'`, memberID).Scan(&status, &memberType, &dept)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	eligible := status == "active" && memberType == "standard"
	var from, to string
	if eligible {
		if from, to, err = place(ctx, tx, memberID, dept); err != nil {
			return err
		}
	}
	primary, err := primaryUnit(ctx, tx, memberID)
	if err != nil {
		return err
	}
	if err := reconcileRules(ctx, tx, memberID, eligible, primary); err != nil {
		return err
	}
	if from != "" && to != "" && from != to {
		return markMoved(ctx, tx, memberID, from, to)
	}
	return nil
}

func primaryUnit(ctx context.Context, tx pgx.Tx, memberID string) (string, error) {
	var id *string
	err := tx.QueryRow(ctx, `select (select unit_id::text from unit_members where member_id = $1 and is_primary
		and (valid_to is null or valid_to >= current_date))`, memberID).Scan(&id)
	if id == nil {
		return "", err
	}
	return *id, err
}

// place porta l'unità principale della persona sull'unità che corrisponde al reparto dell'IdP.
// Restituisce l'unità principale di prima e quella di dopo (vuote se non c'era o non c'è più). Un
// reparto senza unità abbinata chiude la principale che aveva dato l'IdP: la persona entra nella
// coda «da collocare» e non riceve incarichi da regola.
func place(ctx context.Context, tx pgx.Tx, memberID, dept string) (from, to string, err error) {
	if dept == "" {
		return "", "", nil
	}
	var target, current *string
	if err := tx.QueryRow(ctx, `select idp_match_unit($1)::text,
		(select unit_id::text from unit_members where member_id = $2 and is_primary)`, dept, memberID).Scan(&target, &current); err != nil {
		return "", "", err
	}
	if current != nil {
		from = *current
	}
	if target != nil && current != nil && *target == *current {
		return from, from, nil
	}
	if target == nil {
		return from, "", closeIdPPrimary(ctx, tx, memberID, from, "")
	}
	if err := demotePrimary(ctx, tx, memberID); err != nil {
		return "", "", err
	}
	if _, err := tx.Exec(ctx, `insert into unit_members (tenant_id, unit_id, member_id, is_primary, origin)
		values (app_tenant(), $1, $2, true, 'idp')
		on conflict (tenant_id, unit_id, member_id) do update set is_primary = true, valid_to = null`, *target, memberID); err != nil {
		return "", "", err
	}
	return from, *target, record(ctx, tx, engine.Actor{}, "idp.member.place", "member", memberID,
		map[string]any{"from": from, "to": *target})
}

// demotePrimary toglie la qualifica di principale; se l'aveva data l'IdP chiude anche
// l'appartenenza (resta nella storia), altrimenti la persona resta nell'unità.
func demotePrimary(ctx context.Context, tx pgx.Tx, memberID string) error {
	_, err := tx.Exec(ctx, `update unit_members set is_primary = false,
		valid_to = case when origin = 'idp' then current_date - 1 else valid_to end
		where member_id = $1 and is_primary`, memberID)
	return err
}

func closeIdPPrimary(ctx context.Context, tx pgx.Tx, memberID, from, to string) error {
	tag, err := tx.Exec(ctx, `update unit_members set is_primary = false, valid_to = current_date - 1
		where member_id = $1 and is_primary and origin = 'idp'`, memberID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return record(ctx, tx, engine.Actor{}, "idp.member.place", "member", memberID, map[string]any{"from": from, "to": to})
}

type grant struct {
	roleID, unitID, ruleName string
}

func (g grant) key() string { return g.roleID + "|" + g.unitID }

// desiredGrants: per ogni gruppo IdP della persona, ogni regola a ruolo dà (ruolo, unità principale)
// o (ruolo, organizzazione, cioè unità vuota). Senza unità principale una regola «primary_unit» non dà nulla.
func desiredGrants(ctx context.Context, tx pgx.Tx, memberID, primary string) (map[string]grant, error) {
	rows, err := tx.Query(ctx, `select distinct mp.role_id::text, mp.scope, coalesce(nullif(g.display_name, ''), g.external_id)
		from idp_group_members igm
		join idp_group_mappings mp on mp.tenant_id = igm.tenant_id and mp.idp_group_id = igm.idp_group_id and mp.role_id is not null
		join idp_groups g on g.tenant_id = mp.tenant_id and g.id = mp.idp_group_id
		where igm.member_id = $1 order by 3`, memberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]grant{}
	for rows.Next() {
		var g grant
		var scope string
		if err := rows.Scan(&g.roleID, &scope, &g.ruleName); err != nil {
			return nil, err
		}
		if scope == "primary_unit" {
			if primary == "" {
				continue
			}
			g.unitID = primary
		}
		if _, dup := out[g.key()]; !dup {
			out[g.key()] = g
		}
	}
	return out, rows.Err()
}

// reconcileRules porta gli incarichi con origine «idp_rule» della persona all'insieme voluto: toglie
// quelli fuori dall'insieme e crea i mancanti. Chi non è attivo e interno non ne ha.
func reconcileRules(ctx context.Context, tx pgx.Tx, memberID string, eligible bool, primary string) error {
	desired := map[string]grant{}
	if eligible {
		var err error
		if desired, err = desiredGrants(ctx, tx, memberID, primary); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, `select id::text, role_id::text, coalesce(unit_id::text, '') from role_assignments
		where member_id = $1 and origin = 'idp_rule' and revoked_at is null and element_id is null and space_id is null
		and (expires_at is null or expires_at > now()) for update`, memberID)
	if err != nil {
		return err
	}
	type held struct{ id, roleID, unitID string }
	var have []held
	for rows.Next() {
		var h held
		if err := rows.Scan(&h.id, &h.roleID, &h.unitID); err != nil {
			rows.Close()
			return err
		}
		have = append(have, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	kept := map[string]bool{}
	for _, h := range have {
		k := grant{roleID: h.roleID, unitID: h.unitID}.key()
		if _, ok := desired[k]; ok && !kept[k] {
			kept[k] = true
			continue
		}
		if err := revokeGrant(ctx, tx, h.id, h.unitID, "idp_rule_ended"); err != nil {
			return err
		}
	}
	for k, g := range desired {
		if kept[k] {
			continue
		}
		if err := insertGrant(ctx, tx, memberID, g); err != nil {
			return err
		}
	}
	return nil
}

func insertGrant(ctx context.Context, tx pgx.Tx, memberID string, g grant) error {
	var id string
	if err := tx.QueryRow(ctx, `insert into role_assignments (tenant_id, role_id, member_id, unit_id, include_sub, origin, reason)
		values (app_tenant(), $1, $2, nullif($3, '')::uuid, true, 'idp_rule', left($4, 500)) returning id::text`,
		g.roleID, memberID, g.unitID, g.ruleName).Scan(&id); err != nil {
		return err
	}
	return record(ctx, tx, engine.Actor{}, "idp.rule.grant", "role_assignment", id,
		map[string]any{"member_id": memberID, "role_id": g.roleID, "unit_id": g.unitID})
}

func revokeGrant(ctx context.Context, tx pgx.Tx, id, unitID, reason string) error {
	if _, err := tx.Exec(ctx, `update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
		revoke_reason = $2 where id = $1`, id, reason); err != nil {
		return err
	}
	return record(ctx, tx, engine.Actor{}, "idp.rule.revoke", "role_assignment", id, map[string]any{"unit_id": unitID, "reason": reason})
}

// record scrive nel registro; chi amministra può aggiungere la motivazione d'ufficio.
func record(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entityType, id string, payload map[string]any) error {
	if engine.ActsAsAdmin(a) {
		if r := strings.TrimSpace(engine.ByAdminReasonOf(ctx)); r != "" {
			payload["by_admin_reason"] = r
		}
	}
	return audit.Append(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP,
		Action: action, EntityType: entityType, EntityID: id, Payload: payload})
}
