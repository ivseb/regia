package approval

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Approvazioni ferme: sollecito e scadenza.
//
// Prima una «Decisione in attesa» restava così per settimane: niente sollecito, niente scadenza.
//   - Scadenza: l'iter di «Chi approva» può dare alla decisione un termine in giorni lavorativi
//     (Policy.DueDays). All'apertura la richiesta ricorda la data (due_at), contata sul calendario
//     dell'organizzazione.
//   - Sollecito: chi può ritirare la richiesta (chi l'ha chiesta, il demand manager, il PMO, la
//     finanza per i budget) e chi amministra l'iter mandano un sollecito a chi deve decidere adesso.
//     Al massimo uno al giorno, perché un avviso ripetuto si smette di leggerlo.
//   - Escalation: il job del server, passata la scadenza, avvisa una volta sola chi deve decidere,
//     i suoi sostituti in servizio, chi ha chiesto l'approvazione e i responsabili dell'iter, che
//     possono riassegnare il passo (reassign.go).

// maxDueDays: la scadenza più lunga che si può dare a una decisione (tre mesi lavorativi).
const maxDueDays = 60

// remindEvery: tra due solleciti della stessa richiesta.
const remindEvery = 20 * time.Hour

// ErrRemindedRecently: il sollecito di oggi è già partito.
var ErrRemindedRecently = engine.InvalidCode("validation.approval.reminded_recently", "request", "la decisione è già stata sollecitata nelle ultime ore: riprova domani")

// setDue scrive la scadenza della richiesta se l'iter ne prevede una.
func setDue(ctx context.Context, tx pgx.Tx, requestID, policyID string) error {
	if policyID == "" {
		return nil
	}
	var days int
	if err := tx.QueryRow(ctx, `select coalesce((rules->>'due_days')::int, 0) from approval_policies where id = $1`, policyID).Scan(&days); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if days <= 0 {
		return nil
	}
	cal := calendar.Default
	if set, err := calendar.Load(ctx, tx); err == nil {
		cal = set.Default()
	}
	// Fino alla fine del giorno lavorativo di scadenza.
	due := cal.AddWorkdays(time.Now(), days).AddDate(0, 0, 1)
	_, err := tx.Exec(ctx, `update approval_requests set due_at = $2 where id = $1`, requestID, due)
	return err
}

// mayRemind: chi può ritirare la richiesta, o chi amministra l'iter.
func (s *Service) mayRemind(ctx context.Context, tx pgx.Tx, actor engine.Actor, w withdrawInfo) (bool, error) {
	if w.status != "pending" {
		return false, nil
	}
	if (w.requestedBy != "" && w.requestedBy == actor.MemberID) || actor.Has(permTenantAdmin) {
		return true, nil
	}
	if (w.subject == "budget" || w.subject == "budget_transfer") && actor.Has("finance.write") {
		return true, nil
	}
	if w.elementID != "" && actor.MemberID != "" {
		ok, err := engine.HasRole(ctx, tx, w.elementID, actor.MemberID, withdrawRoles)
		if err != nil || ok {
			return ok, err
		}
	}
	// Documento controllato: sollecita anche il PM del progetto che il documento documenta.
	if w.subject == "kb_document" && w.elementID != "" {
		if ok, err := mayRemindAsProjectManager(ctx, tx, actor.MemberID, w.elementID); err != nil || ok {
			return ok, err
		}
	}
	var policyID, stage, typeKey string
	if err := tx.QueryRow(ctx, `select coalesce(rq.policy_id::text, ''), coalesce(p.stage, ''), coalesce(et.key, '')
		from approval_requests rq
		left join approval_policies p on p.tenant_id = rq.tenant_id and p.id = rq.policy_id
		left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
		left join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
		where rq.id = $1`, w.id).Scan(&policyID, &stage, &typeKey); err != nil {
		return false, err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return false, err
	}
	return CanAdministerIn(scope, actor, policyID, stage, w.subject, typeKey), nil
}

// activeAssignees sono chi decide i passi attivi della richiesta: persone, gruppi e organi.
func activeAssignees(ctx context.Context, tx pgx.Tx, requestID string) (members, groups, bodies []string, err error) {
	err = tx.QueryRow(ctx, `select
		coalesce(array_agg(distinct a.member_id::text) filter (where a.member_id is not null), '{}'),
		coalesce(array_agg(distinct a.group_id::text) filter (where a.group_id is not null), '{}'),
		coalesce(array_agg(distinct a.body_id::text) filter (where a.body_id is not null), '{}')
		from approval_step_assignees a
		join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
		where st.request_id = $1 and st.decision = 'pending'
		  and st.ordinal = (select min(ordinal) from approval_steps where request_id = $1 and decision = 'pending')`,
		requestID).Scan(&members, &groups, &bodies)
	if err != nil {
		return nil, nil, nil, err
	}
	// I sostituti in servizio di chi decide ricevono l'avviso anche loro: possono decidere al suo posto.
	rows, err := tx.Query(ctx, `select distinct d.to_member_id::text from delegations d
		where d.from_member_id = any($1::uuid[]) and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to`, members)
	if err != nil {
		return nil, nil, nil, err
	}
	subs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return append(members, subs...), groups, bodies, err
}

// Remind manda il sollecito a chi deve decidere adesso.
func (s *Service) Remind(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) error {
	_, err := s.RemindWho(ctx, tx, actor, requestID)
	return err
}

// RemindWho è Remind e dice a chi è andato il sollecito («Sollecito mandato a 2 persone: …»).
func (s *Service) RemindWho(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) ([]string, error) {
	w, err := loadWithdraw(ctx, tx, requestID, true)
	if err != nil {
		return nil, err
	}
	if w.elementID != "" && !(w.requestedBy != "" && w.requestedBy == actor.MemberID) { // chi l'ha chiesta la vede
		if ok, err := s.eng.CanRead(ctx, tx, actor, w.elementID); err != nil || !ok {
			if err != nil {
				return nil, err
			}
			return nil, engine.ErrNotFound
		}
	}
	if w.status != "pending" {
		return nil, ErrNotPending
	}
	ok, err := s.mayRemind(ctx, tx, actor, w)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	var last *time.Time
	if err := tx.QueryRow(ctx, `select reminded_at from approval_requests where id = $1`, w.id).Scan(&last); err != nil {
		return nil, err
	}
	if last != nil && time.Since(*last) < remindEvery {
		return nil, ErrRemindedRecently
	}
	members, groups, bodies, err := activeAssignees(ctx, tx, w.id)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update approval_requests set reminded_at = now() where id = $1`, w.id); err != nil {
		return nil, err
	}
	if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: w.elementID, ActorID: actor.MemberID,
		Members: members, Groups: groups, Bodies: bodies, Payload: map[string]any{"event": "reminder", "request_id": w.id, "stage": w.stage}}); err != nil {
		return nil, err
	}
	if w.elementID != "" {
		if err := engine.AddActivity(ctx, tx, w.elementID, actor.MemberID, "approval", "reminded", map[string]any{"request_id": w.id, "stage": w.stage}, nil); err != nil {
			return nil, err
		}
	}
	names, err := deciderNames(ctx, tx, members, groups, bodies)
	if err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "approval.remind", EntityType: "approval_request", EntityID: w.id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"element_id": w.elementID, "stage": w.stage}}); err != nil {
		return nil, err
	}
	return names, nil
}

// fillRemind dice, per le richieste in attesa, se chi guarda può sollecitarle.
func (s *Service) fillRemind(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqs []RequestView, subjects, requesters map[string]string, elementID string) error {
	for i := range reqs {
		if reqs[i].Status != "pending" {
			continue
		}
		if reqs[i].CanWithdraw {
			reqs[i].CanRemind = true
			continue
		}
		ok, err := s.mayRemind(ctx, tx, actor, withdrawInfo{id: reqs[i].ID, elementID: elementID, status: reqs[i].Status,
			subject: subjects[reqs[i].ID], stage: reqs[i].Stage, requestedBy: requesters[reqs[i].ID]})
		if err != nil {
			return err
		}
		reqs[i].CanRemind = ok
	}
	return s.fillWho(ctx, tx, reqs)
}

// RunDeadlines esegue il controllo delle scadenze a intervalli finché ctx non è chiuso.
func (s *Service) RunDeadlines(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "approval_deadlines")
		n, err := s.CheckDeadlines(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("controllo delle scadenze delle approvazioni", "error", err)
		} else if n > 0 {
			log.Info("approvazioni scadute: escalation mandate", "requests", n)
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

// CheckDeadlines manda le escalation delle approvazioni scadute in tutti i tenant.
func (s *Service) CheckDeadlines(ctx context.Context, d *db.DB) (int, error) {
	// Solo l'elenco dei tenant passa dal ruolo di piattaforma; il resto gira sotto RLS.
	rows, err := d.Owner.Query(ctx, `select distinct tenant_id::text from approval_requests
		where status = 'pending' and due_at is not null and due_at < now() and escalated_at is null`)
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
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.CheckDeadlinesTenant(ctx, tx)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckDeadlinesTenant manda le escalation nel tenant della transazione; restituisce quante.
func (s *Service) CheckDeadlinesTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	type late struct {
		id, elementID, stage, requestedBy, policyID string
		due                                         time.Time
	}
	rows, err := tx.Query(ctx, `select id::text, coalesce(element_id::text, ''), stage, coalesce(requested_by::text, ''), coalesce(policy_id::text, ''), due_at
		from approval_requests where status = 'pending' and due_at is not null and due_at < now() and escalated_at is null
		for update skip locked`)
	if err != nil {
		return 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (late, error) {
		var l late
		err := r.Scan(&l.id, &l.elementID, &l.stage, &l.requestedBy, &l.policyID, &l.due)
		return l, err
	})
	if err != nil {
		return 0, err
	}
	for _, l := range list {
		if _, err := tx.Exec(ctx, `update approval_requests set escalated_at = now() where id = $1`, l.id); err != nil {
			return 0, err
		}
		// La scadenza era la fine del giorno: si mostra il giorno.
		due := l.due.AddDate(0, 0, -1).Format("02/01/2006")
		members, groups, bodies, err := activeAssignees(ctx, tx, l.id)
		if err != nil {
			return 0, err
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: l.elementID,
			Members: members, Groups: groups, Bodies: bodies, Payload: map[string]any{"event": "overdue", "request_id": l.id, "stage": l.stage, "due": due}}); err != nil {
			return 0, err
		}
		var waiting string
		if err := tx.QueryRow(ctx, `select coalesce(string_agg(distinct coalesce(m.display_name, g.name, b.name), ', '), '')
			from approval_step_assignees a
			join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
			left join members m on m.tenant_id = a.tenant_id and m.id = a.member_id
			left join groups g on g.tenant_id = a.tenant_id and g.id = a.group_id
			left join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
			where st.request_id = $1 and st.decision = 'pending'`, l.id).Scan(&waiting); err != nil {
			return 0, err
		}
		// Chi ha chiesto e i responsabili dell'iter (o dell'intera area delle approvazioni): persone, gruppi e chi
		// sta nelle unità a cui l'incarico è dato.
		var ownerMembers, ownerGroups []string
		if err := tx.QueryRow(ctx, `with o as (
			select * from config_assignments
			where area = $1 and ((kind = '' and key = '') or (kind = $2 and key = $3)))
			select
			coalesce((select array_agg(distinct m.id::text) from members m where m.status = 'active'
			  and exists (select from o where o.group_id is null and assignment_held(o.member_id, null, o.holder_unit_id, m.id))), '{}'),
			coalesce((select array_agg(distinct o.group_id::text) from o where o.group_id is not null), '{}')`,
			engine.AreaApprovals, engine.KindApprovalPolicy, l.policyID).Scan(&ownerMembers, &ownerGroups); err != nil {
			return 0, err
		}
		if l.requestedBy != "" {
			ownerMembers = append(ownerMembers, l.requestedBy)
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: l.elementID,
			Members: ownerMembers, Groups: ownerGroups, Exclude: members,
			Payload: map[string]any{"event": "escalation", "request_id": l.id, "stage": l.stage, "due": due, "waiting": strings.TrimSpace(waiting)}}); err != nil {
			return 0, err
		}
		if l.elementID == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, l.elementID, "", "approval", "overdue", map[string]any{"request_id": l.id, "stage": l.stage, "due": due}, nil); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}
