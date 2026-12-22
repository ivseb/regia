package approval

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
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

// approverLabelSQL resta testuale: stalled.go lo incolla dentro una query più grande sostituendo il
// parametro del passo (inner), cosa che sqlc non esprime.
//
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
	r, err := policysql.New(tx).StepAdminForUpdate(ctx, stepID)
	if errors.Is(err, pgx.ErrNoRows) {
		return stepAdmin{}, engine.ErrNotFound
	}
	if err != nil {
		return stepAdmin{}, err
	}
	return stepAdmin{requestID: r.RequestID, elementID: r.ElementID, reqStatus: r.Status, decision: r.Decision,
		stage: r.Stage, subject: r.Subject, typeKey: r.TypeKey, requestedBy: r.RequestedBy, policyID: r.PolicyID, ordinal: int(r.Ordinal),
		memberID: r.MemberID, bodyID: r.BodyID, roleKey: r.RoleKey, pool: r.Pool}, nil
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
	q := policysql.New(tx)
	name, err := s.checkReassignTarget(ctx, tx, q, actor, st, stepID, memberID)
	if err != nil {
		return err
	}
	var from string // testuale per lo stesso motivo
	if err := tx.QueryRow(ctx, approverLabelSQL, stepID).Scan(&from); err != nil {
		return err
	}

	if err := q.ClearStepMembers(ctx, stepID); err != nil {
		return err
	}
	if err := q.ClearStepSignatures(ctx, stepID); err != nil {
		return err
	}
	if err := q.ReassignStepTo(ctx, policysql.ReassignStepToParams{ID: stepID, MemberID: &memberID, FromLabel: &from,
		By: sqlval.OptionalString(actor.MemberID), Reason: &reason}); err != nil {
		return err
	}
	if err := q.RefreshAssignees(ctx, st.requestID); err != nil {
		return err
	}

	// Avviso alla persona nuova (e ai suoi delegati) se tocca a lei adesso; per un passo futuro
	// l'avviso arriva quando il passo si attiva, come per gli altri.
	isActive, err := notifyReassigned(ctx, tx, q, actor, st, memberID)
	if err != nil {
		return err
	}

	if st.elementID != "" {
		if err := engine.AddActivity(ctx, tx, st.elementID, actor.MemberID, "approval", "reassigned",
			reassignActivity{StepID: stepID, From: from, To: name, Reason: reason}, nil); err != nil {
			return err
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.step.reassign", EntityType: "approval_step", EntityID: stepID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		reassignAudit{RequestID: st.requestID, ElementID: sqlval.OptionalString(st.elementID), Reason: reason, Active: isActive,
			Before: reassignBefore{Approver: from, MemberID: st.memberID, BodyID: st.bodyID, RoleKey: st.roleKey, Pool: st.pool},
			After:  reassignAfter{Approver: name, MemberID: memberID}})
}

// checkReassignTarget verifica che la persona scelta possa ricevere il passo (esiste, separazione dei compiti, non è già
// l'unica assegnataria) e ne restituisce il nome.
func (s *Service) checkReassignTarget(ctx context.Context, tx pgx.Tx, q *policysql.Queries, actor engine.Actor, st stepAdmin, stepID, memberID string) (string, error) {
	var name string
	if engine.IsUUID(memberID) {
		var err error
		name, err = q.ReassignTargetName(ctx, memberID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}
	if name == "" {
		return "", engine.InvalidCode("validation.approval.reassign_member", "member_id", "scegli una persona attiva dell'organizzazione")
	}
	// Chi amministra può prendere il passo su di sé anche se ha chiesto lui l'approvazione: lo decide d'ufficio.
	toSelf := AdminDecides(actor) && memberID == actor.MemberID
	if s.separate[st.subject] && st.requestedBy == memberID && !toSelf {
		return "", engine.InvalidCode("validation.approval.reassign_requester", "member_id", "chi ha chiesto l'approvazione non può deciderla (separazione dei compiti)")
	}
	// Separazione dei passi: chi ha chiesto l'approvazione o ne ha deciso un altro passo non decide questo.
	if why, err := excludedWhy(ctx, tx, stepID, memberID); err != nil {
		return "", err
	} else if why != "" && !toSelf {
		return "", engine.InvalidCode("validation.approval.reassign_excluded", "member_id",
			"questa persona ha chiesto l'approvazione o ne ha già deciso un altro passo: scegli un'altra persona")
	}
	// SQL testuale: incolla il frammento condiviso candidatesSQL (vedi il commento di approverLabelSQL).
	var only []string
	if err := tx.QueryRow(ctx, `select coalesce(array_agg(distinct c.member_id::text), '{}') from (`+candidatesSQL+`) c(member_id)
		where c.member_id is not null`, stepID).Scan(&only); err != nil {
		return "", err
	}
	if len(only) == 1 && only[0] == memberID {
		return "", engine.InvalidCode("validation.approval.reassign_same", "member_id", "il passo è già di questa persona")
	}
	return name, nil
}

// notifyReassigned avvisa la persona nuova (e i suoi delegati) se il passo è quello attivo; restituisce se lo è.
func notifyReassigned(ctx context.Context, tx pgx.Tx, q *policysql.Queries, actor engine.Actor, st stepAdmin, memberID string) (bool, error) {
	active, err := q.ActiveStepOrdinal(ctx, st.requestID)
	if err != nil {
		return false, err
	}
	isActive := st.ordinal == int(active)
	if isActive && st.elementID != "" {
		who, err := q.ReassignRecipients(ctx, memberID)
		if err != nil {
			return false, err
		}
		stage, err := q.RequestStage(ctx, st.requestID)
		if err != nil {
			return false, err
		}
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: st.elementID, ActorID: actor.MemberID,
			Members: who}, reassignNotice{RequestID: st.requestID, Stage: stage, Reassigned: true}); err != nil {
			return false, err
		}
	}
	return isActive, nil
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
	rows, err := policysql.New(tx).ReassignStepViews(ctx, ids)
	if err != nil {
		return err
	}
	type info struct {
		open, byRole           bool
		stage, subject, typeOf string
		policyID               string
		v                      StepView
	}
	byID := make(map[string]info, len(rows))
	for _, r := range rows {
		x := info{open: r.Open, byRole: r.ByRole, stage: r.Stage, subject: r.Subject, typeOf: r.TypeKey, policyID: r.PolicyID}
		x.v.ReassignedFrom, x.v.ReassignedBy, x.v.ReassignedAt, x.v.ReassignReason = r.ReassignedFrom, r.ReassignedBy, r.ReassignedAt, r.ReassignReason
		byID[r.ID] = x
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
