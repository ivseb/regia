package access

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// newItem è una voce fotografata al lancio.
type newItem struct {
	kind                                    string
	memberID, groupID, roleID, assignmentID *string
	applicationID, accountID                *string
	appRole, subject, target                string
	snapshot                                map[string]any
	reviewerKeys                            []string // chiavi dei revisori scelti, in ordine (group:…, role:…, app:…, externals)
	chain                                   []string // responsabili dell'unità dell'incarico verso l'alto, dopo le chiavi
	owner                                   *string  // owner dell'applicazione (responsabile del team), dopo le chiavi
	reviewer                                *string
}

func strp(s string) *string { return &s }

func dormant(last *time.Time, now time.Time) bool {
	return last == nil || now.Sub(*last) > dormantDays*24*time.Hour
}

func hasPart(sc Scope, p string) bool {
	for _, x := range sc.Parts {
		if x == p {
			return true
		}
	}
	return false
}

// snapshotRegia fotografa ruoli, gruppi, ruoli dei gruppi ed esterni secondo il perimetro.
func (s *Service) snapshotRegia(ctx context.Context, tx pgx.Tx, c *Campaign) ([]newItem, error) {
	now := s.Now()
	out := []newItem{}
	sc := c.Scope
	if hasPart(sc, PartRoles) {
		rows, err := tx.Query(ctx, `
			select ra.id::text, r.id::text, r.name, r.permissions, m.id::text, m.display_name, coalesce(nullif(m.email, ''), a.email, ''),
			       m.member_type, m.origin, m.status, a.last_login_at, ra.expires_at
			from role_assignments ra
			join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
			left join accounts a on a.id = m.account_id
			where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and m.status in ('active', 'invited')
			  and (cardinality($1::uuid[]) = 0 or r.id = any($1::uuid[]))
			order by lower(m.display_name), lower(r.name)`, sc.Roles)
		if err != nil {
			return nil, err
		}
		var asg, roleID, roleName, memberID, name, email, typ, origin, status string
		var perms []string
		var last, exp *time.Time
		if _, err := pgx.ForEachRow(rows, []any{&asg, &roleID, &roleName, &perms, &memberID, &name, &email, &typ, &origin, &status, &last, &exp}, func() error {
			out = append(out, newItem{kind: "role", memberID: strp(memberID), roleID: strp(roleID), assignmentID: strp(asg),
				subject: name, target: roleName, reviewerKeys: []string{"role:" + roleID},
				snapshot: map[string]any{"email": email, "member_type": typ, "origin": origin, "status": status, "last_login_at": last,
					"dormant": dormant(last, now), "permissions": perms, "admin": isAdmin(perms), "expires_at": exp}})
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if hasPart(sc, PartGroups) {
		rows, err := tx.Query(ctx, `
			select g.id::text, g.name, m.id::text, m.display_name, coalesce(nullif(m.email, ''), a.email, ''), m.member_type, m.origin, m.status,
			       a.last_login_at, gm.expires_at,
			       exists (select 1 from idp_group_mappings x where x.group_id = g.id),
			       coalesce((select array_agg(r.name order by r.name) from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			                 where ra.group_id = g.id and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null), '{}')
			from group_members gm
			join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
			join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
			left join accounts a on a.id = m.account_id
			where g.system_kind is null and m.status in ('active', 'invited')
			  and (cardinality($1::uuid[]) = 0 or g.id = any($1::uuid[]))
			order by lower(m.display_name), lower(g.name)`, sc.Groups)
		if err != nil {
			return nil, err
		}
		var groupID, groupName, memberID, name, email, typ, origin, status string
		var last, exp *time.Time
		var managed bool
		var roles []string
		if _, err := pgx.ForEachRow(rows, []any{&groupID, &groupName, &memberID, &name, &email, &typ, &origin, &status, &last, &exp, &managed, &roles}, func() error {
			out = append(out, newItem{kind: "group", memberID: strp(memberID), groupID: strp(groupID), subject: name, target: groupName,
				reviewerKeys: []string{"group:" + groupID},
				snapshot: map[string]any{"email": email, "member_type": typ, "origin": origin, "status": status, "last_login_at": last,
					"dormant": dormant(last, now), "idp_managed": managed, "roles": roles, "expires_at": exp}})
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if hasPart(sc, PartGroupRoles) {
		rows, err := tx.Query(ctx, `
			select ra.id::text, r.id::text, r.name, r.permissions, g.id::text, g.name, g.system_kind is not null,
			       (select count(*) from group_members x where x.group_id = g.id), exists (select 1 from idp_group_mappings x where x.group_id = g.id),
			       ra.expires_at
			from role_assignments ra
			join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
			where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
			  and (cardinality($1::uuid[]) = 0 or g.id = any($1::uuid[]))
			  and (cardinality($2::uuid[]) = 0 or r.id = any($2::uuid[]))
			order by lower(g.name), lower(r.name)`, sc.Groups, sc.Roles)
		if err != nil {
			return nil, err
		}
		var asg, roleID, roleName, groupID, groupName string
		var perms []string
		var system, managed bool
		var members int
		var exp *time.Time
		if _, err := pgx.ForEachRow(rows, []any{&asg, &roleID, &roleName, &perms, &groupID, &groupName, &system, &members, &managed, &exp}, func() error {
			out = append(out, newItem{kind: "group_role", groupID: strp(groupID), roleID: strp(roleID), assignmentID: strp(asg),
				subject: groupName, target: roleName, reviewerKeys: []string{"group:" + groupID, "role:" + roleID},
				snapshot: map[string]any{"permissions": perms, "admin": isAdmin(perms), "system_group": system, "members": members,
					"idp_managed": managed, "expires_at": exp}})
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if hasPart(sc, PartExternals) {
		rows, err := tx.Query(ctx, `
			select m.id::text, m.display_name, coalesce(nullif(m.email, ''), a.email, ''), m.member_type, m.origin, m.status, a.last_login_at,
			       m.access_until, (select count(*) from role_assignments sh where sh.member_id = m.id and sh.element_id is not null)
			from members m left join accounts a on a.id = m.account_id
			where m.status in ('active', 'invited')
			  and not exists (select 1 from role_assignments ra where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and assignment_held(ra.member_id, null::uuid, ra.holder_unit_id, m.id))
			  and not exists (select 1 from role_assignments ra join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
			                  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and g.system_kind is null and ra.group_id in (select member_groups(m.id)))
			order by lower(m.display_name)`)
		if err != nil {
			return nil, err
		}
		var memberID, name, email, typ, origin, status string
		var last, until *time.Time
		var stakes int
		if _, err := pgx.ForEachRow(rows, []any{&memberID, &name, &email, &typ, &origin, &status, &last, &until, &stakes}, func() error {
			out = append(out, newItem{kind: "membership", memberID: strp(memberID), subject: name, target: "",
				reviewerKeys: []string{PartExternals},
				snapshot: map[string]any{"email": email, "member_type": typ, "origin": origin, "status": status, "last_login_at": last,
					"dormant": dormant(last, now), "access_until": until, "stakeholder_roles": stakes}})
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if hasPart(sc, PartUnitAssignments) {
		more, err := s.snapshotUnitAssignments(ctx, tx, c)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

func isAdmin(perms []string) bool {
	for _, p := range perms {
		if p == "*" || p == "tenant.admin" {
			return true
		}
	}
	return false
}

// snapshotApps fotografa i conti attivi delle applicazioni del perimetro: una voce per ruolo.
func (s *Service) snapshotApps(ctx context.Context, tx pgx.Tx, c *Campaign) ([]newItem, error) {
	now := s.Now()
	out := []newItem{}
	if len(c.Scope.Applications) == 0 {
		return nil, invalid("validation.access.no_applications", "scope", "scegli almeno un'applicazione")
	}
	for _, appID := range c.Scope.Applications {
		app, err := resolveApp(ctx, tx, appID)
		if err != nil {
			return nil, err
		}
		var owner *string
		if err := tx.QueryRow(ctx, `select t.manager_id::text from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
			where a.element_id = $1`, app.ID).Scan(&owner); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		rows, err := tx.Query(ctx, `
			select x.id::text, x.account_key, x.email, x.display_name, x.roles, x.privileged, x.last_login_at, x.member_id::text, m.display_name, m.status
			from app_accounts x left join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
			where x.application_id = $1 and x.status = 'active'
			order by lower(coalesce(nullif(x.display_name, ''), x.account_key))`, app.ID)
		if err != nil {
			return nil, err
		}
		n := 0
		var id, key, email, name string
		var roles []string
		var priv bool
		var last *time.Time
		var memberID, memberName, memberStatus *string
		if _, err := pgx.ForEachRow(rows, []any{&id, &key, &email, &name, &roles, &priv, &last, &memberID, &memberName, &memberStatus}, func() error {
			n++
			subject := name
			if subject == "" {
				subject = key
			}
			mstatus := "none"
			if memberStatus != nil {
				mstatus = *memberStatus
			}
			list := roles
			if len(list) == 0 {
				list = []string{""}
			}
			for _, role := range list {
				target := app.Title
				if role != "" {
					target += " · " + role
				}
				out = append(out, newItem{kind: "app_role", applicationID: strp(app.ID), accountID: strp(id), memberID: memberID, appRole: role,
					subject: subject, target: target, reviewerKeys: []string{"app:" + app.ID}, owner: owner,
					snapshot: map[string]any{"account_key": key, "email": email, "display_name": name, "privileged": priv,
						"last_login_at": last, "dormant": dormant(last, now), "member_status": mstatus, "member_name": memberName,
						"application_key": app.Key, "application": app.Title, "roles": roles}})
			}
			return nil
		}); err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, &engine.ValidationError{Code: "validation.access.no_accounts", Field: "scope",
				Msg: "l'applicazione " + app.Key + " non ha conti importati", Params: map[string]any{"application": app.Key}}
		}
	}
	return out, nil
}

// Launch fotografa le voci, assegna i revisori e apre la campagna.
func (s *Service) Launch(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*Campaign, error) {
	if !canManage(a) {
		return nil, engine.ErrForbidden
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status != "draft" {
		return nil, invalid("access.not_draft", "status", "la campagna è già stata lanciata")
	}
	var items []newItem
	if c.Kind == KindRegia {
		if len(c.Scope.Parts) == 0 {
			return nil, invalid("validation.access.no_parts", "scope", "scegli che cosa rivedere")
		}
		items, err = s.snapshotRegia(ctx, tx, c)
	} else {
		items, err = s.snapshotApps(ctx, tx, c)
	}
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, invalid("validation.access.empty", "scope", "nel perimetro non c'è nessun accesso da rivedere")
	}
	if len(items) > maxItems {
		return nil, invalid("validation.access.too_many", "scope", "troppe voci per una campagna: restringi il perimetro")
	}
	// Revisori attivi (i revisori scelti possono essere stati sospesi dopo).
	active := map[string]bool{}
	rows, err := tx.Query(ctx, `select id::text from members where status = 'active' and account_id is not null`)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		active[id] = true
	}
	for i := range items {
		items[i].reviewer = pickReviewer(c, &items[i], a.MemberID, active)
	}
	b := &pgx.Batch{}
	for _, it := range items {
		b.Queue(`insert into access_review_items (tenant_id, id, campaign_id, kind, member_id, group_id, role_id, assignment_id, application_id,
			account_id, app_role, subject_label, target_label, snapshot, reviewer_id, reminded_at)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, now())`,
			db.NewID(), c.ID, it.kind, it.memberID, it.groupID, it.roleID, it.assignmentID, it.applicationID, it.accountID, it.appRole,
			it.subject, it.target, it.snapshot, it.reviewer)
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update access_campaigns set status = 'open', launched_by = $2, launched_at = now() where id = $1`, c.ID, sqlval.Nullable(a.MemberID)); err != nil {
		return nil, err
	}
	perReviewer := map[string]int{}
	for _, it := range items {
		if it.reviewer != nil {
			perReviewer[*it.reviewer]++
		}
	}
	for rid, n := range perReviewer {
		if rid == a.MemberID {
			continue // chi lancia sa già che cosa gli tocca
		}
		if err := s.notifyCampaign(ctx, tx, c, "review_assigned", []string{rid}, n); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, a, "access.campaign.launch", c.ID, map[string]any{"items": len(items), "reviewers": len(perReviewer)}); err != nil {
		return nil, err
	}
	return s.load(ctx, tx, a, c.ID, false)
}

// pickReviewer sceglie il revisore di una voce: i revisori scelti per la voce, poi l'owner
// dell'applicazione (per gli incarichi su unità, i responsabili dell'unità verso l'alto), poi il predefinito, poi chi lancia. Nessuno rivede sé stesso; senza
// candidati la voce resta senza revisore e la riassegna chi gestisce la campagna.
func pickReviewer(c *Campaign, it *newItem, launcher string, active map[string]bool) *string {
	cands := []string{}
	for _, k := range it.reviewerKeys {
		if v := c.Reviewers[k]; v != "" {
			cands = append(cands, v)
		}
	}
	cands = append(cands, it.chain...)
	if it.owner != nil {
		cands = append(cands, *it.owner)
	}
	if c.DefaultReviewer != nil {
		cands = append(cands, c.DefaultReviewer.ID)
	}
	if launcher != "" {
		cands = append(cands, launcher)
	}
	for _, cand := range cands {
		if !active[cand] || (it.memberID != nil && *it.memberID == cand) {
			continue
		}
		v := cand
		return &v
	}
	return nil
}

// notifyCampaign avvisa i destinatari di un evento della campagna (count: le voci che li riguardano).
func (s *Service) notifyCampaign(ctx context.Context, tx pgx.Tx, c *Campaign, event string, to []string, count int) error {
	p := map[string]any{"event": event, "campaign_id": c.ID, "number": c.Number, "title": c.Title, "count": count}
	if c.DueOn != nil {
		p["due"] = *c.DueOn
	}
	_, err := notify.EmitDirect(ctx, tx, notify.KindAccess, to, p)
	return err
}
