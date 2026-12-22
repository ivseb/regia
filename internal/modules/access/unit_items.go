package access

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/access/internal/accesssql"
	"regia/internal/platform/admin"
	"regia/internal/platform/sqlval"
)

// Parte della campagna: gli incarichi dati su un'unità o su un oggetto. Li rivede il responsabile
// dell'unità, non chi gestisce gli accessi.
const PartUnitAssignments = "unit_assignments"

// unitChains dà, per ogni unità, i responsabili dall'unità stessa verso l'alto: il primo è chi la guida,
// poi quello del primo antenato che ne ha uno, e così via.
func unitChains(ctx context.Context, tx pgx.Tx) (map[string][]string, error) {
	rows, err := accesssql.New(tx).OrgUnitChain(ctx)
	if err != nil {
		return nil, err
	}
	type node struct{ parent, manager *string }
	nodes := map[string]node{}
	for _, r := range rows {
		nodes[r.ID] = node{r.ParentID, r.ManagerID}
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
	rows, err := accesssql.New(tx).SnapshotUnitAssignments(ctx, c.Scope.Roles)
	if err != nil {
		return nil, err
	}
	out := make([]newItem, 0, len(rows))
	for _, r := range rows {
		scope, where, owning := "unit", sqlval.Deref(r.UnitName), sqlval.Deref(r.UnitID)
		if r.ElementID != nil {
			scope, where, owning = "element", sqlval.Deref(r.ElementRef)+" "+sqlval.Deref(r.ElementTitle), sqlval.Deref(r.ElementUnitID)
		}
		holderKind := "member"
		switch {
		case r.GroupID != nil:
			holderKind = "group"
		case r.HolderUnitID != nil:
			holderKind = "unit"
		}
		out = append(out, newItem{kind: "unit_assignment", memberID: r.MemberID, assignmentID: strp(r.AssignmentID), roleID: strp(r.RoleID),
			subject: r.Holder, target: r.RoleName + " · " + where, chain: chains[owning],
			snapshot: unitAssignmentSnapshot{Scope: scope, HolderKind: holderKind, UnitID: r.UnitID, ElementID: r.ElementID,
				Origin: r.Origin, Reason: r.Reason, ExpiresAt: r.ExpiresAt, Permissions: r.Permissions, Admin: isAdmin(r.Permissions)}})
	}
	return out, nil
}

// revokeUnitAssignment toglie un incarico su unità o su oggetto per decisione del revisore: l'incarico resta nella
// storia con chi l'ha tolto e il motivo (la nota della decisione).
func revokeUnitAssignment(ctx context.Context, tx pgx.Tx, a engine.Actor, itemID, assignmentID string) error {
	q := accesssql.New(tx)
	note, err := q.ItemNote(ctx, itemID)
	if err != nil {
		return err
	}
	revoked, err := q.RevokeUnitAssignment(ctx, accesssql.RevokeUnitAssignmentParams{ID: assignmentID,
		RevokedBy: sqlval.OptionalString(a.MemberID), Reason: note})
	if errors.Is(err, pgx.ErrNoRows) {
		return admin.ErrGone
	}
	if err != nil {
		return err
	}
	return auditAppend(ctx, tx, a, "assignment.revoke", "role_assignment", assignmentID,
		unitAssignmentRevokedPayload{UnitID: revoked.UnitID, ElementID: revoked.ElementID, Reason: note, Via: "access_review", Item: itemID})
}
