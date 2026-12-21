package access

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Giro periodico della revisione degli accessi, per ogni organizzazione attiva:
//  1. toglie i ruoli e le appartenenze ai gruppi scaduti (audit access.expired, avviso a chi li
//     aveva impostati); nei gruppi governati dall'IdP la scadenza si ignora e si cancella;
//  2. avvisa sette giorni prima chi ha impostato una scadenza e la persona;
//  3. chiude le segnalazioni «da fare nell'IdP» quando l'IdP ha tolto la persona dal gruppo;
//  4. manda i promemoria ai revisori e avvisa chi ha lanciato una campagna scaduta;
//  5. revoca gli incarichi manuali di chi ha cambiato unità che nessuno ha confermato in tempo.

const expiryNoticeDays = 7

// Run esegue il giro subito e poi a ogni intervallo.
func (s *Service) Run(ctx context.Context, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	run := func() {
		if n, err := telemetry.Run(ctx, "access", s.RunOnce); err != nil {
			log.Warn("revisione degli accessi: giro periodico", "error", err)
		} else if n > 0 {
			log.Info("revisione degli accessi: giro periodico", "operations", n)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// RunOnce fa un giro su tutte le organizzazioni attive (solo l'elenco passa dal ruolo di piattaforma).
func (s *Service) RunOnce(ctx context.Context) (int, error) {
	rows, err := s.db.Owner.Query(ctx, `select id::text from tenants where status = 'active'`)
	if err != nil {
		return 0, err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := s.db.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.RunTenant(ctx, tx)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// RunTenant è il giro per l'organizzazione della transazione.
func (s *Service) RunTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	if ok, err := db.TryTenantJob(ctx, tx, "access_review"); err != nil || !ok {
		return 0, err
	}
	n := 0
	for _, step := range []func(context.Context, pgx.Tx) (int, error){s.expire, s.expiryNotices, s.resolveIdP, s.reminders, s.lapseAssignments} {
		k, err := step(ctx, tx)
		if err != nil {
			return n, err
		}
		n += k
	}
	return n, nil
}

func sysAudit(ctx context.Context, tx pgx.Tx, action, entityType, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id, Payload: payload})
}

// expire toglie ruoli e appartenenze scaduti. Una rimozione che lascerebbe l'organizzazione senza
// amministratori non si fa (resta, e si riprova al giro dopo).
func (s *Service) expire(ctx context.Context, tx pgx.Tx) (int, error) {
	n := 0
	rows, err := tx.Query(ctx, `select ra.id::text, ra.role_id::text, r.name, ra.member_id::text, ra.group_id::text, coalesce(m.display_name, g.name, u.name, ''),
		ra.expiry_set_by::text
		from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
		left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
		left join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.holder_unit_id
		where ra.expires_at is not null and ra.expires_at <= now() for update of ra skip locked`)
	if err != nil {
		return 0, err
	}
	type roleExp struct {
		id, role, roleName, holder string
		member, group, setBy       *string
	}
	var list []roleExp
	var x roleExp
	if _, err := pgx.ForEachRow(rows, []any{&x.id, &x.role, &x.roleName, &x.member, &x.group, &x.holder, &x.setBy}, func() error {
		list = append(list, x)
		return nil
	}); err != nil {
		return 0, err
	}
	for _, it := range list {
		ok, err := removeIfAdminRemains(ctx, tx, `delete from role_assignments where id = $1`, it.id)
		if err != nil {
			return n, err
		}
		if !ok {
			continue
		}
		if err := sysAudit(ctx, tx, "access.expired", "role", it.role, map[string]any{"assignment": it.id, "member": it.member, "group": it.group}); err != nil {
			return n, err
		}
		if it.setBy != nil {
			p := map[string]any{"event": "expired", "what": "role", "member": it.holder, "role": it.roleName}
			if it.member != nil {
				p["member_id"] = *it.member
			}
			if _, err := notify.EmitDirect(ctx, tx, notify.KindAccess, []string{*it.setBy}, p); err != nil {
				return n, err
			}
		}
		n++
	}
	// Gruppi governati dall'IdP: la scadenza non vale, decide l'IdP.
	if _, err := tx.Exec(ctx, `update group_members gm set expires_at = null, expiry_set_by = null, expiry_reminded_at = null
		where gm.expires_at is not null and exists (select 1 from idp_group_mappings x where x.group_id = gm.group_id)`); err != nil {
		return n, err
	}
	grows, err := tx.Query(ctx, `select gm.group_id::text, g.name, gm.member_id::text, m.display_name, gm.expiry_set_by::text
		from group_members gm join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
		join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
		where gm.expires_at is not null and gm.expires_at <= now() for update of gm skip locked`)
	if err != nil {
		return n, err
	}
	type groupExp struct {
		group, groupName, member, memberName string
		setBy                                *string
	}
	var glist []groupExp
	var g groupExp
	if _, err := pgx.ForEachRow(grows, []any{&g.group, &g.groupName, &g.member, &g.memberName, &g.setBy}, func() error {
		glist = append(glist, g)
		return nil
	}); err != nil {
		return n, err
	}
	for _, it := range glist {
		ok, err := removeIfAdminRemains(ctx, tx, `delete from group_members where group_id = $1 and member_id = $2`, it.group, it.member)
		if err != nil {
			return n, err
		}
		if !ok {
			continue
		}
		if err := sysAudit(ctx, tx, "access.expired", "group", it.group, map[string]any{"member": it.member}); err != nil {
			return n, err
		}
		if it.setBy != nil {
			if _, err := notify.EmitDirect(ctx, tx, notify.KindAccess, []string{*it.setBy}, map[string]any{"event": "expired", "what": "group",
				"member": it.memberName, "group": it.groupName, "member_id": it.member}); err != nil {
				return n, err
			}
		}
		n++
	}
	return n, nil
}

// removeIfAdminRemains esegue la cancellazione in un punto di salvataggio e la annulla se
// l'organizzazione resterebbe senza amministratori attivi.
func removeIfAdminRemains(ctx context.Context, tx pgx.Tx, sql string, args ...any) (bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	if _, err := sp.Exec(ctx, sql, args...); err != nil {
		_ = sp.Rollback(ctx)
		return false, err
	}
	var admins int
	if err := sp.QueryRow(ctx, `select count(*) from members m
		where m.status = 'active' and m.account_id is not null and (m.access_until is null or m.access_until > now())
		  and exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		              where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin']
		                and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))`).Scan(&admins); err != nil {
		_ = sp.Rollback(ctx)
		return false, err
	}
	if admins == 0 {
		return false, sp.Rollback(ctx)
	}
	return true, sp.Commit(ctx)
}

// expiryNotices avvisa, una volta, chi ha impostato una scadenza vicina e la persona.
func (s *Service) expiryNotices(ctx context.Context, tx pgx.Tx) (int, error) {
	n := 0
	type notice struct {
		kind, memberID, member, role, group string
		at                                  time.Time
		setBy                               *string
		key1, key2                          string
	}
	var list []notice
	rows, err := tx.Query(ctx, `
		select 'member', m.id::text, m.display_name, '', '', m.access_until, m.access_until_set_by::text, m.id::text, ''
		from members m where m.access_until is not null and m.access_until_reminded_at is null and m.status = 'active'
		  and m.access_until > now() and m.access_until <= now() + make_interval(days => $1)
		union all
		select 'role', m.id::text, m.display_name, r.name, '', ra.expires_at, ra.expiry_set_by::text, ra.id::text, ''
		from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
		where ra.expires_at is not null and ra.expiry_reminded_at is null and ra.expires_at > now() and ra.expires_at <= now() + make_interval(days => $1)
		union all
		select 'group', m.id::text, m.display_name, '', g.name, gm.expires_at, gm.expiry_set_by::text, gm.group_id::text, gm.member_id::text
		from group_members gm join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
		join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
		where gm.expires_at is not null and gm.expiry_reminded_at is null and gm.expires_at > now() and gm.expires_at <= now() + make_interval(days => $1)`,
		expiryNoticeDays)
	if err != nil {
		return 0, err
	}
	var x notice
	if _, err := pgx.ForEachRow(rows, []any{&x.kind, &x.memberID, &x.member, &x.role, &x.group, &x.at, &x.setBy, &x.key1, &x.key2}, func() error {
		list = append(list, x)
		return nil
	}); err != nil {
		return 0, err
	}
	for _, it := range list {
		to := []string{it.memberID}
		if it.setBy != nil && *it.setBy != it.memberID {
			to = append(to, *it.setBy)
		}
		if _, err := notify.EmitDirect(ctx, tx, notify.KindAccess, to, map[string]any{"event": "expiry_soon", "what": it.kind,
			"member": it.member, "member_id": it.memberID, "role": it.role, "group": it.group, "at": it.at.UTC().Format(time.DateOnly)}); err != nil {
			return n, err
		}
		var err error
		switch it.kind {
		case "member":
			_, err = tx.Exec(ctx, `update members set access_until_reminded_at = now() where id = $1`, it.key1)
		case "role":
			_, err = tx.Exec(ctx, `update role_assignments set expiry_reminded_at = now() where id = $1`, it.key1)
		case "group":
			_, err = tx.Exec(ctx, `update group_members set expiry_reminded_at = now() where group_id = $1 and member_id = $2`, it.key1, it.key2)
		}
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// resolveIdP chiude le segnalazioni all'IdP quando la persona non è più nel gruppo.
func (s *Service) resolveIdP(ctx context.Context, tx pgx.Tx) (int, error) {
	tag, err := tx.Exec(ctx, `update access_review_items i set outcome = 'idp_done', outcome_code = 'idp_verified', outcome_at = now()
		where i.outcome = 'idp_todo' and i.kind = 'group'
		  and not exists (select 1 from group_members gm where gm.group_id = i.group_id and gm.member_id = i.member_id)`)
	return int(tag.RowsAffected()), err
}

// reminders manda i promemoria ai revisori (ogni reminder_days giorni; ogni giorno negli ultimi due
// prima della scadenza) e avvisa una volta chi ha lanciato una campagna scaduta.
func (s *Service) reminders(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx, `
		select c.id::text, i.reviewer_id::text, count(*)
		from access_campaigns c join access_review_items i on i.tenant_id = c.tenant_id and i.campaign_id = c.id
		where c.status = 'open' and i.decision = 'pending' and i.reviewer_id is not null
		  and (i.reminded_at is null
		       or i.reminded_at < now() - make_interval(days => c.reminder_days)
		       or (c.due_on is not null and c.due_on - current_date between 0 and 2 and i.reminded_at < now() - interval '20 hours'))
		group by c.id, i.reviewer_id`)
	if err != nil {
		return 0, err
	}
	type due struct {
		campaign, reviewer string
		count              int
	}
	var list []due
	var d due
	if _, err := pgx.ForEachRow(rows, []any{&d.campaign, &d.reviewer, &d.count}, func() error { list = append(list, d); return nil }); err != nil {
		return 0, err
	}
	n := 0
	cache := map[string]*Campaign{}
	get := func(id string) (*Campaign, error) {
		if c, ok := cache[id]; ok {
			return c, nil
		}
		c, err := scanCampaign(tx.QueryRow(ctx, campaignSelect+` where c.id = $2::uuid`, nil, id))
		if err != nil {
			return nil, err
		}
		cache[id] = c
		return c, nil
	}
	for _, it := range list {
		c, err := get(it.campaign)
		if err != nil {
			return n, err
		}
		if err := s.notifyCampaign(ctx, tx, c, "review_reminder", []string{it.reviewer}, it.count); err != nil {
			return n, err
		}
		if _, err := tx.Exec(ctx, `update access_review_items set reminded_at = now() where campaign_id = $1 and reviewer_id = $2 and decision = 'pending'`,
			it.campaign, it.reviewer); err != nil {
			return n, err
		}
		n++
	}
	orows, err := tx.Query(ctx, `update access_campaigns c set overdue_noticed_on = current_date
		where c.status = 'open' and c.due_on is not null and c.due_on < current_date and c.overdue_noticed_on is null
		  and exists (select 1 from access_review_items i where i.campaign_id = c.id and i.decision = 'pending')
		returning c.id::text`)
	if err != nil {
		return n, err
	}
	over, err := pgx.CollectRows(orows, pgx.RowTo[string])
	if err != nil {
		return n, err
	}
	for _, id := range over {
		c, err := get(id)
		if err != nil {
			return n, err
		}
		to := []string{}
		for _, p := range []*Person{c.LaunchedBy, c.CreatedBy} {
			if p != nil && (len(to) == 0 || to[0] != p.ID) {
				to = append(to, p.ID)
			}
		}
		if err := s.notifyCampaign(ctx, tx, c, "review_overdue", to, c.Counts.Pending); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
