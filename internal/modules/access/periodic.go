package access

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/modules/access/internal/accesssql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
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
	tenants, err := accesssql.New(s.db.Owner).ActiveTenantIDs(ctx)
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

func sysAudit(ctx context.Context, tx pgx.Tx, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id}, payload)
}

// expire toglie ruoli e appartenenze scaduti. Una rimozione che lascerebbe l'organizzazione senza
// amministratori non si fa (resta, e si riprova al giro dopo).
func (s *Service) expire(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := expireRoles(ctx, tx)
	if err != nil {
		return n, err
	}
	// Gruppi governati dall'IdP: la scadenza non vale, decide l'IdP.
	if err := accesssql.New(tx).ClearIdPGroupExpiry(ctx); err != nil {
		return n, err
	}
	k, err := expireGroupMembers(ctx, tx)
	return n + k, err
}

func expireRoles(ctx context.Context, tx pgx.Tx) (int, error) {
	n := 0
	list, err := accesssql.New(tx).ExpiredRoleAssignments(ctx)
	if err != nil {
		return 0, err
	}
	for _, it := range list {
		ok, err := removeIfAdminRemains(ctx, tx, func(q *accesssql.Queries) error { return q.DeleteRoleAssignment(ctx, it.ID) })
		if err != nil {
			return n, err
		}
		if !ok {
			continue
		}
		if err := sysAudit(ctx, tx, "access.expired", "role", it.RoleID, accessExpiredRolePayload{Assignment: it.ID, Member: it.MemberID, Group: it.GroupID}); err != nil {
			return n, err
		}
		if it.ExpirySetBy != nil {
			if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindAccess, []string{*it.ExpirySetBy},
				roleExpiredNotice{Event: "expired", What: "role", Member: it.Holder, Role: it.RoleName, MemberID: it.MemberID}); err != nil {
				return n, err
			}
		}
		n++
	}
	return n, nil
}

func expireGroupMembers(ctx context.Context, tx pgx.Tx) (int, error) {
	n := 0
	list, err := accesssql.New(tx).ExpiredGroupMembers(ctx)
	if err != nil {
		return 0, err
	}
	for _, it := range list {
		ok, err := removeIfAdminRemains(ctx, tx, func(q *accesssql.Queries) error {
			return q.DeleteGroupMember(ctx, accesssql.DeleteGroupMemberParams{GroupID: it.GroupID, MemberID: it.MemberID})
		})
		if err != nil {
			return n, err
		}
		if !ok {
			continue
		}
		if err := sysAudit(ctx, tx, "access.expired", "group", it.GroupID, accessExpiredGroupPayload{Member: it.MemberID}); err != nil {
			return n, err
		}
		if it.ExpirySetBy != nil {
			if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindAccess, []string{*it.ExpirySetBy},
				groupExpiredNotice{Event: "expired", What: "group", Member: it.MemberName, Group: it.GroupName, MemberID: it.MemberID}); err != nil {
				return n, err
			}
		}
		n++
	}
	return n, nil
}

// removeIfAdminRemains esegue la cancellazione in un punto di salvataggio e la annulla se
// l'organizzazione resterebbe senza amministratori attivi.
func removeIfAdminRemains(ctx context.Context, tx pgx.Tx, remove func(*accesssql.Queries) error) (bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	q := accesssql.New(sp)
	if err := remove(q); err != nil {
		_ = sp.Rollback(ctx)
		return false, err
	}
	admins, err := q.CountActiveAdmins(ctx)
	if err != nil {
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
	q := accesssql.New(tx)
	list, err := q.ExpiringSoon(ctx, expiryNoticeDays)
	if err != nil {
		return 0, err
	}
	for _, it := range list {
		to := []string{it.MemberID}
		if it.SetBy != nil && *it.SetBy != it.MemberID {
			to = append(to, *it.SetBy)
		}
		if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindAccess, to, expirySoonNotice{Event: "expiry_soon", What: it.Kind,
			Member: it.MemberName, MemberID: it.MemberID, Role: it.RoleName, Group: it.GroupName, At: it.At.UTC().Format(time.DateOnly)}); err != nil {
			return n, err
		}
		var err error
		switch it.Kind {
		case "member":
			err = q.MarkMemberExpiryReminded(ctx, it.Key1)
		case "role":
			err = q.MarkRoleExpiryReminded(ctx, it.Key1)
		case "group":
			err = q.MarkGroupExpiryReminded(ctx, accesssql.MarkGroupExpiryRemindedParams{GroupID: it.Key1, MemberID: it.Key2})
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
	n, err := accesssql.New(tx).ResolveIdPTodo(ctx)
	return int(n), err
}

// reminders manda i promemoria ai revisori (ogni reminder_days giorni; ogni giorno negli ultimi due
// prima della scadenza) e avvisa una volta chi ha lanciato una campagna scaduta.
func (s *Service) reminders(ctx context.Context, tx pgx.Tx) (int, error) {
	q := accesssql.New(tx)
	list, err := q.DueReminders(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	cache := map[string]*Campaign{}
	get := func(id string) (*Campaign, error) {
		if c, ok := cache[id]; ok {
			return c, nil
		}
		c, err := readCampaign(ctx, tx, "", id, false)
		if err != nil {
			return nil, err
		}
		cache[id] = c
		return c, nil
	}
	for _, it := range list {
		c, err := get(it.CampaignID)
		if err != nil {
			return n, err
		}
		reviewer := sqlval.Deref(it.ReviewerID)
		if err := s.notifyCampaign(ctx, tx, c, "review_reminder", []string{reviewer}, int(it.Items)); err != nil {
			return n, err
		}
		if err := q.MarkReminded(ctx, accesssql.MarkRemindedParams{CampaignID: it.CampaignID, ReviewerID: &reviewer}); err != nil {
			return n, err
		}
		n++
	}
	over, err := q.NoticeOverdueCampaigns(ctx)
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
