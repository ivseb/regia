package approval

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Riassegnare un passo fermo (configurazione delegata).
//
// Un passo ancora aperto (attivo o futuro) di una richiesta in attesa può fermarsi: lo sponsor è
// uscito dall'azienda, l'organo non si riunisce, nessuno dell'insieme risponde. Chi amministra
// l'iter (CanAdminister, admin.go) lo sposta su una persona precisa, con una motivazione
// obbligatoria. Il passo diventa di quella persona come se la politica l'avesse indicata per
// nome: via il ruolo, l'organo e l'insieme. Si ricalcolano gli assegnatari («Da fare» li legge),
// la persona nuova riceve l'avviso se il passo è attivo, e storia della richiesta e audit
// registrano da chi a chi e perché. Le decisioni già prese (in seduta, per delega) non cambiano:
// si riassegnano solo i passi in attesa. Valgono le deleghe della persona nuova, come per ogni passo.

// approverLabelSQL descrive chi decide il passo ($1), come lo si leggeva prima della riassegnazione:
// la persona, l'organo, il ruolo con chi lo ricopre oggi sulla richiesta, o le persone dell'insieme.
const approverLabelSQL = `
	select coalesce(m.display_name, b.name, 'Gruppo ' || g0.name,
	       case when st.approver_role_key is not null then coalesce(r.name, st.approver_role_key) || coalesce(' · ' || (
	         select string_agg(coalesce(hm.display_name, 'gruppo ' || hg.name, hu.name), ', ' order by coalesce(hm.display_name, hg.name, hu.name))
	         from signer_assignments(rq.element_id, r.id, coalesce(st.approver_level, 'element'), st.approver_level_unit_id) sh
	         left join members hm on hm.tenant_id = sh.tenant_id and hm.id = sh.member_id
	         left join groups hg on hg.tenant_id = sh.tenant_id and hg.id = sh.group_id
	         left join org_units hu on hu.tenant_id = sh.tenant_id and hu.id = sh.holder_unit_id
	         ), '') end,
	       (select string_agg(pm.display_name, ', ' order by pm.display_name)
	         from approval_step_members sm join members pm on pm.tenant_id = sm.tenant_id and pm.id = sm.member_id
	         where sm.tenant_id = st.tenant_id and sm.step_id = st.id),
	       '')
	from approval_steps st
	join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
	left join members m on m.tenant_id = st.tenant_id and m.id = st.approver_member_id
	left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
	left join groups g0 on g0.tenant_id = st.tenant_id and g0.id = st.approver_group_id
	left join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
	where st.id = $1`

// stepAdmin sono i dati di un passo che servono per dire chi lo amministra.
type stepAdmin struct {
	requestID, elementID, reqStatus, decision string
	stage, subject, typeKey, requestedBy      string
	policyID                                  string
	ordinal                                   int
	memberID, bodyID, roleKey                 *string
	pool                                      bool
}

func loadStepAdmin(ctx context.Context, tx pgx.Tx, stepID string) (stepAdmin, error) {
	var s stepAdmin
	err := tx.QueryRow(ctx, `select st.request_id, coalesce(rq.element_id::text, ''), rq.status, st.decision,
		coalesce(p.stage, ''), rq.subject, coalesce(et.key, ''), coalesce(rq.requested_by::text, ''), coalesce(rq.policy_id::text, ''), st.ordinal,
		st.approver_member_id::text, st.approver_body_id::text, st.approver_role_key, st.approver_pool
		from approval_steps st
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		left join approval_policies p on p.tenant_id = rq.tenant_id and p.id = rq.policy_id
		left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
		left join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
		where st.id = $1
		for update of st, rq`, stepID).Scan(&s.requestID, &s.elementID, &s.reqStatus, &s.decision,
		&s.stage, &s.subject, &s.typeKey, &s.requestedBy, &s.policyID, &s.ordinal, &s.memberID, &s.bodyID, &s.roleKey, &s.pool)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, engine.ErrNotFound
	}
	return s, err
}

// Reassign sposta un passo aperto su una persona precisa (vedi sopra).
func (s *Service) Reassign(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID, memberID, reason string) error {
	if !engine.IsUUID(stepID) {
		return engine.ErrNotFound
	}
	st, err := loadStepAdmin(ctx, tx, stepID)
	if err != nil {
		return err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return err
	}
	if !CanAdministerIn(scope, actor, st.policyID, st.stage, st.subject, st.typeKey) {
		return engine.ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return engine.InvalidCode("validation.approval.reassign_reason", "reason", "scrivi perché riassegni il passo: resta nella storia della richiesta")
	}
	if st.reqStatus != "pending" || st.decision != "pending" {
		return engine.InvalidCode("validation.approval.reassign_closed", "id", "il passo è già deciso o la richiesta è chiusa: non si riassegna")
	}
	memberID = strings.ToLower(strings.TrimSpace(memberID))
	var name string
	if engine.IsUUID(memberID) {
		err = tx.QueryRow(ctx, `select display_name from members where id = $1 and status = 'active'
			and member_type not in ('requester', 'service') and (access_until is null or access_until > now())`, memberID).Scan(&name)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	if name == "" {
		return engine.InvalidCode("validation.approval.reassign_member", "member_id", "scegli una persona attiva dell'organizzazione")
	}
	// Chi amministra può prendere il passo su di sé anche se ha chiesto lui l'approvazione: lo decide d'ufficio.
	toSelf := AdminDecides(actor) && memberID == actor.MemberID
	if s.separate[st.subject] && st.requestedBy == memberID && !toSelf {
		return engine.InvalidCode("validation.approval.reassign_requester", "member_id", "chi ha chiesto l'approvazione non può deciderla (separazione dei compiti)")
	}
	// Separazione dei passi: chi ha chiesto l'approvazione o ne ha deciso un altro passo non decide questo.
	if why, err := excludedWhy(ctx, tx, stepID, memberID); err != nil {
		return err
	} else if why != "" && !toSelf {
		return engine.InvalidCode("validation.approval.reassign_excluded", "member_id",
			"questa persona ha chiesto l'approvazione o ne ha già deciso un altro passo: scegli un'altra persona")
	}
	var only []string
	if err := tx.QueryRow(ctx, `select coalesce(array_agg(distinct c.member_id::text), '{}') from (`+candidatesSQL+`) c(member_id)
		where c.member_id is not null`, stepID).Scan(&only); err != nil {
		return err
	}
	if len(only) == 1 && only[0] == memberID {
		return engine.InvalidCode("validation.approval.reassign_same", "member_id", "il passo è già di questa persona")
	}
	var from string
	if err := tx.QueryRow(ctx, approverLabelSQL, stepID).Scan(&from); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `delete from approval_step_members where step_id = $1`, stepID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from approval_step_signatures where step_id = $1`, stepID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update approval_steps set approver_member_id = $2, approver_body_id = null, approver_role_key = null, approver_group_id = null,
		approver_pool = false, reassigned_from = $3, reassigned_by = $4, reassigned_at = now(), reassign_reason = $5
		where id = $1`, stepID, memberID, from, sqlval.Nullable(actor.MemberID), reason); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "select approval_refresh_assignees($1)", st.requestID); err != nil {
		return err
	}

	// Avviso alla persona nuova (e ai suoi delegati) se tocca a lei adesso; per un passo futuro
	// l'avviso arriva quando il passo si attiva, come per gli altri.
	var active int
	if err := tx.QueryRow(ctx, `select min(ordinal) from approval_steps where request_id = $1 and decision = 'pending'`, st.requestID).Scan(&active); err != nil {
		return err
	}
	isActive := st.ordinal == active
	if isActive && st.elementID != "" {
		rows, err := tx.Query(ctx, `select $1::uuid::text union select d.to_member_id::text from delegations d
			where d.from_member_id = $1 and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to`, memberID)
		if err != nil {
			return err
		}
		who, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		var stage string
		if err := tx.QueryRow(ctx, `select stage from approval_requests where id = $1`, st.requestID).Scan(&stage); err != nil {
			return err
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: st.elementID, ActorID: actor.MemberID,
			Members: who, Payload: map[string]any{"request_id": st.requestID, "stage": stage, "reassigned": true}}); err != nil {
			return err
		}
	}

	if st.elementID != "" {
		if err := engine.AddActivity(ctx, tx, st.elementID, actor.MemberID, "approval", "reassigned",
			map[string]any{"step_id": stepID, "from": from, "to": name, "reason": reason}, nil); err != nil {
			return err
		}
	}
	before := map[string]any{"approver": from, "member_id": st.memberID, "body_id": st.bodyID, "role_key": st.roleKey, "pool": st.pool}
	return audit.Append(ctx, tx, audit.Event{Action: "approval.step.reassign", EntityType: "approval_step", EntityID: stepID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"request_id": st.requestID, "element_id": sqlval.Nullable(st.elementID), "reason": reason, "active": isActive,
			"before": before, "after": map[string]any{"approver": name, "member_id": memberID}}})
}

// fillReassign completa i passi di ForElement con la riassegnazione: chi guarda può riassegnare
// (CanReassign, solo i passi aperti) e i dati dell'ultima riassegnazione.
func (s *Service) fillReassign(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqs []RequestView) error {
	if len(reqs) == 0 {
		return nil
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return err
	}
	ids := make([]string, len(reqs))
	for i, r := range reqs {
		ids[i] = r.ID
	}
	rows, err := tx.Query(ctx, `select st.id::text, st.decision = 'pending' and rq.status = 'pending',
		coalesce(p.stage, ''), rq.subject, coalesce(et.key, ''), coalesce(rq.policy_id::text, ''),
		st.reassigned_from, rb.display_name, st.reassigned_at, st.reassign_reason, st.approver_role_key is not null
		from approval_steps st
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		left join approval_policies p on p.tenant_id = rq.tenant_id and p.id = rq.policy_id
		left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
		left join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
		left join members rb on rb.tenant_id = st.tenant_id and rb.id = st.reassigned_by
		where st.request_id = any($1::uuid[])`, ids)
	if err != nil {
		return err
	}
	type info struct {
		open, byRole           bool
		stage, subject, typeOf string
		policyID               string
		v                      StepView
	}
	byID := map[string]info{}
	for rows.Next() {
		var id string
		var x info
		if err := rows.Scan(&id, &x.open, &x.stage, &x.subject, &x.typeOf, &x.policyID,
			&x.v.ReassignedFrom, &x.v.ReassignedBy, &x.v.ReassignedAt, &x.v.ReassignReason, &x.byRole); err != nil {
			rows.Close()
			return err
		}
		byID[id] = x
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range reqs {
		for j := range reqs[i].Steps {
			st := &reqs[i].Steps[j]
			x, ok := byID[st.ID]
			if !ok {
				continue
			}
			st.ReassignedFrom, st.ReassignedBy, st.ReassignedAt, st.ReassignReason = x.v.ReassignedFrom, x.v.ReassignedBy, x.v.ReassignedAt, x.v.ReassignReason
			st.CanReassign = x.open && CanAdministerIn(scope, actor, x.policyID, x.stage, x.subject, x.typeOf)
			st.CanRecompute = st.CanReassign && x.byRole
		}
	}
	return nil
}
