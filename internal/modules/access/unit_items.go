package access

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/admin"
	"regia/internal/platform/sqlval"
)

// Parte della campagna: gli incarichi dati su un'unità o su un oggetto. Li rivede il responsabile
// dell'unità, non chi gestisce gli accessi.
const PartUnitAssignments = "unit_assignments"

// unitChains dà, per ogni unità, i responsabili dall'unità stessa verso l'alto: il primo è chi la guida,
// poi quello del primo antenato che ne ha uno, e così via.
func unitChains(ctx context.Context, tx pgx.Tx) (map[string][]string, error) {
	rows, err := tx.Query(ctx, `select id::text, parent_id::text, manager_id::text from org_units where not archived`)
	if err != nil {
		return nil, err
	}
	type node struct{ parent, manager *string }
	nodes := map[string]node{}
	var id string
	var parent, manager *string
	if _, err := pgx.ForEachRow(rows, []any{&id, &parent, &manager}, func() error {
		nodes[id] = node{parent, manager}
		return nil
	}); err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(nodes))
	for start := range nodes {
		chain := []string{}
		for cur, hops := start, 0; hops < 64; hops++ {
			n, ok := nodes[cur]
			if !ok {
				break
			}
			if n.manager != nil {
				chain = append(chain, *n.manager)
			}
			if n.parent == nil {
				break
			}
			cur = *n.parent
		}
		out[start] = chain
	}
	return out, nil
}

// snapshotUnitAssignments fotografa gli incarichi attivi su unità e oggetti. Sono esclusi quelli che nascono dall'IdP
// o da una sua regola (si rivede la regola), quelli d'emergenza (hanno il loro riesame) e quelli di sistema.
// Il revisore è il responsabile dell'unità dell'incarico, o dell'unità responsabile dell'oggetto, o
// del primo antenato che ne ha uno; mai il titolare stesso.
func (s *Service) snapshotUnitAssignments(ctx context.Context, tx pgx.Tx, c *Campaign) ([]newItem, error) {
	chains, err := unitChains(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		select ra.id::text, r.id::text, r.name, r.permissions, ra.member_id::text, ra.group_id::text, ra.holder_unit_id::text,
		       coalesce(m.display_name, g.name, hu.name, ''), ra.unit_id::text, u.name, ra.element_id::text, e.ref, e.title,
		       e.unit_id::text, ra.origin, ra.expires_at, coalesce(ra.reason, '')
		from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
		left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
		left join org_units hu on hu.tenant_id = ra.tenant_id and hu.id = ra.holder_unit_id
		left join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.unit_id
		left join elements e on e.tenant_id = ra.tenant_id and e.id = ra.element_id and e.deleted_at is null
		where (ra.unit_id is not null or e.id is not null) and ra.revoked_at is null and assignment_active(ra.valid_from, ra.expires_at)
		  and ra.origin not in ('idp', 'idp_rule', 'emergency', 'system') and (m.id is null or m.status in ('active', 'invited'))
		  and (cardinality($1::uuid[]) = 0 or r.id = any($1::uuid[]))
		order by lower(coalesce(m.display_name, g.name, hu.name, '')), lower(r.name)`, c.Scope.Roles)
	if err != nil {
		return nil, err
	}
	out := []newItem{}
	var asg, roleID, roleName, holder, origin, reason string
	var perms []string
	var memberID, groupID, holderUnit, unitID, unitName, elementID, elementRef, elementTitle, elementUnit *string
	var exp *time.Time
	_, err = pgx.ForEachRow(rows, []any{&asg, &roleID, &roleName, &perms, &memberID, &groupID, &holderUnit, &holder, &unitID, &unitName,
		&elementID, &elementRef, &elementTitle, &elementUnit, &origin, &exp, &reason}, func() error {
		scope, where, owning := "unit", sqlval.Deref(unitName), sqlval.Deref(unitID)
		if elementID != nil {
			scope, where, owning = "element", sqlval.Deref(elementRef)+" "+sqlval.Deref(elementTitle), sqlval.Deref(elementUnit)
		}
		holderKind := "member"
		switch {
		case groupID != nil:
			holderKind = "group"
		case holderUnit != nil:
			holderKind = "unit"
		}
		out = append(out, newItem{kind: "unit_assignment", memberID: memberID, assignmentID: strp(asg), roleID: strp(roleID),
			subject: holder, target: roleName + " · " + where, chain: chains[owning],
			snapshot: map[string]any{"scope": scope, "holder_kind": holderKind, "unit_id": unitID, "element_id": elementID,
				"origin": origin, "reason": reason, "expires_at": exp, "permissions": perms, "admin": isAdmin(perms)}})
		return nil
	})
	return out, err
}

// revokeUnitAssignment toglie un incarico su unità o su oggetto per decisione del revisore: l'incarico resta nella
// storia con chi l'ha tolto e il motivo (la nota della decisione).
func revokeUnitAssignment(ctx context.Context, tx pgx.Tx, a engine.Actor, itemID, assignmentID string) error {
	var note string
	if err := tx.QueryRow(ctx, `select note from access_review_items where id = $1`, itemID).Scan(&note); err != nil {
		return err
	}
	var unitID, elementID *string
	err := tx.QueryRow(ctx, `update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
		revoked_by = nullif($2, '')::uuid, revoke_reason = nullif($3, '')
		where id = $1 and (unit_id is not null or element_id is not null) and revoked_at is null
		  and (expires_at is null or expires_at > now())
		returning unit_id::text, element_id::text`, assignmentID, a.MemberID, note).Scan(&unitID, &elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return admin.ErrGone
	}
	if err != nil {
		return err
	}
	return auditAppend(ctx, tx, a, "assignment.revoke", "role_assignment", assignmentID,
		map[string]any{"unit_id": unitID, "element_id": elementID, "reason": note, "via": "access_review", "item": itemID})
}
