// Package identityrules lega l'identità aziendale agli incarichi: l'IdP decide identità, stato, unità
// principale e gruppi; Regia decide ruoli, incarichi manuali, organi e sostituzioni. Qui stanno
// l'unità principale che arriva dal reparto dell'IdP (con la coda «da collocare»), le regole
// «gruppo IdP ⇒ ruolo sull'unità principale o sull'organizzazione» e la conferma degli incarichi
// manuali di chi cambia unità.
package identityrules

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/identityrules/internal/identityrulessql"
	"regia/internal/platform/sqlval"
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
	m, err := identityrulessql.New(tx).MemberForSync(ctx, memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	eligible := m.Status == "active" && m.MemberType == "standard"
	var from, to string
	if eligible {
		if from, to, err = place(ctx, tx, memberID, m.Department); err != nil {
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
	id, err := identityrulessql.New(tx).PrimaryUnit(ctx, memberID)
	return sqlval.Deref(id), err
}

// place porta l'unità principale della persona sull'unità che corrisponde al reparto dell'IdP.
// Restituisce l'unità principale di prima e quella di dopo (vuote se non c'era o non c'è più). Un
// reparto senza unità abbinata chiude la principale che aveva dato l'IdP: la persona entra nella
// coda «da collocare» e non riceve incarichi da regola.
func place(ctx context.Context, tx pgx.Tx, memberID, dept string) (from, to string, err error) {
	if dept == "" {
		return "", "", nil
	}
	p, err := identityrulessql.New(tx).PlacementOf(ctx, identityrulessql.PlacementOfParams{Department: dept, MemberID: memberID})
	if err != nil {
		return "", "", err
	}
	target, current := p.Target, p.Current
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
	if err := identityrulessql.New(tx).PlaceIdpPrimary(ctx, identityrulessql.PlaceIdpPrimaryParams{UnitID: *target, MemberID: memberID}); err != nil {
		return "", "", err
	}
	return from, *target, record(ctx, tx, engine.Actor{}, "idp.member.place", "member", memberID, &placeAudit{From: from, To: *target})
}

// demotePrimary toglie la qualifica di principale; se l'aveva data l'IdP chiude anche
// l'appartenenza (resta nella storia), altrimenti la persona resta nell'unità.
func demotePrimary(ctx context.Context, tx pgx.Tx, memberID string) error {
	return identityrulessql.New(tx).DemotePrimary(ctx, memberID)
}

func closeIdPPrimary(ctx context.Context, tx pgx.Tx, memberID, from, to string) error {
	n, err := identityrulessql.New(tx).CloseIdpPrimary(ctx, memberID)
	if err != nil || n == 0 {
		return err
	}
	return record(ctx, tx, engine.Actor{}, "idp.member.place", "member", memberID, &placeAudit{From: from, To: to})
}

type grant struct {
	roleID, unitID, ruleName string
}

func (g grant) key() string { return g.roleID + "|" + g.unitID }

// desiredGrants: per ogni gruppo IdP della persona, ogni regola a ruolo dà (ruolo, unità principale)
// o (ruolo, organizzazione, cioè unità vuota). Senza unità principale una regola «primary_unit» non dà nulla.
func desiredGrants(ctx context.Context, tx pgx.Tx, memberID, primary string) (map[string]grant, error) {
	rows, err := identityrulessql.New(tx).DesiredGrants(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := map[string]grant{}
	for _, r := range rows {
		g := grant{roleID: r.RoleID, ruleName: r.RuleName}
		if sqlval.Deref(r.Scope) == "primary_unit" {
			if primary == "" {
				continue
			}
			g.unitID = primary
		}
		if _, dup := out[g.key()]; !dup {
			out[g.key()] = g
		}
	}
	return out, nil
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
	have, err := identityrulessql.New(tx).HeldRuleGrants(ctx, memberID)
	if err != nil {
		return err
	}
	kept := map[string]bool{}
	for _, h := range have {
		k := grant{roleID: h.RoleID, unitID: h.UnitID}.key()
		if _, ok := desired[k]; ok && !kept[k] {
			kept[k] = true
			continue
		}
		if err := revokeGrant(ctx, tx, h.ID, h.UnitID, "idp_rule_ended"); err != nil {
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
	id, err := identityrulessql.New(tx).InsertRuleGrant(ctx, identityrulessql.InsertRuleGrantParams{
		RoleID: g.roleID, MemberID: memberID, UnitID: g.unitID, Reason: g.ruleName})
	if err != nil {
		return err
	}
	return record(ctx, tx, engine.Actor{}, "idp.rule.grant", "role_assignment", id,
		&grantAudit{MemberID: memberID, RoleID: g.roleID, UnitID: g.unitID})
}

func revokeGrant(ctx context.Context, tx pgx.Tx, id, unitID, reason string) error {
	if err := identityrulessql.New(tx).RevokeRuleGrant(ctx, identityrulessql.RevokeRuleGrantParams{ID: id, Reason: reason}); err != nil {
		return err
	}
	return record(ctx, tx, engine.Actor{}, "idp.rule.revoke", "role_assignment", id, &revokeAudit{UnitID: unitID, Reason: reason})
}
