package projects

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Rettifiche: un SAL o un deliverable accettati per errore non si
// potevano correggere. Il SAL accettato non si annullava, quello dopo non poteva dichiarare meno
// (claim_backwards) e il deliverable accettato non si riapriva.
//
// «Annulla l'accettazione», con un motivo obbligatorio:
//   - il SAL torna respinto: non conta più per l'avanzamento né per gli importi accettati, e il
//     fornitore (o il PM) ne dichiara uno nuovo con i numeri giusti;
//   - il deliverable torna da consegnare: il fornitore lo consegna di nuovo.
//
// Lo fa chi decide (il PM e il PMO del progetto, projects.plan) o la finanza (finance.write): la
// decisione conta per i pagamenti. Restano chi, quando e perché (revoked_*), l'attività sul work
// package, il registro (plan.claim.revoke, plan.deliverable.revoke) e un avviso al contatto del
// fornitore.

// canRevoke: chi decide su SAL e deliverable, oppure la finanza.
func canRevoke(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	if actor.Has("finance.write") {
		return true, nil
	}
	return canDecide(ctx, tx, actor, projectID)
}

func revokeReason(note string) (string, error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return "", engine.InvalidCode("validation.projects.revoke_reason", "note", "spiega perché l'accettazione va annullata")
	}
	if len(note) > 2000 {
		return "", engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	return note, nil
}

// RevokeClaim annulla l'accettazione di un SAL: torna respinto e l'avanzamento del work package si
// ricalcola sui SAL accettati che restano.
func (s *Service) RevokeClaim(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*SupplierView, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeProgressClaim {
		return nil, engine.ErrNotFound
	}
	var projectID, wpID string
	var number int
	if err := tx.QueryRow(ctx, "select project_id::text, work_package_id::text, number from ext_progress_claim where element_id = $1", el.ID).Scan(&projectID, &wpID, &number); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if ok, err := canRevoke(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	if note, err = revokeReason(note); err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `update ext_progress_claim set status = 'rejected', revoked_by = $2, revoked_at = now(), revoke_note = $3
		where element_id = $1 and status = 'accepted'`, el.ID, sqlval.Nullable(actor.MemberID), note)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, engine.InvalidCode("validation.projects.revoke_status", "status", "si annulla solo l'accettazione di un SAL accettato")
	}
	if err := forceState(ctx, tx, el.ID, TypeProgressClaim, "Respinto"); err != nil {
		return nil, err
	}
	// L'avanzamento dai SAL che restano entra nello storico, come all'accettazione: senza, il work
	// package mostrerebbe ancora la percentuale del SAL annullato.
	var rows []claimRow
	var contract *int64
	if err := tx.QueryRow(ctx, `select `+contractAmountSQL+`,
		coalesce((select jsonb_agg(jsonb_build_object('Percent', c.percent::float8, 'Amount', c.amount_cents) order by c.number)
		  from ext_progress_claim c join elements ce on ce.tenant_id = c.tenant_id and ce.id = c.element_id and ce.deleted_at is null and (ce.confidential_root_id is null or conf_viewer_ok(ce.confidential_root_id))
		  where c.work_package_id = w.element_id and c.status = 'accepted'), '[]'::jsonb)
		from ext_work_package w where w.element_id = $1`, wpID).Scan(&contract, &rows); err != nil {
		return nil, err
	}
	v := 0.0
	if p := claimProgress(rows, contract); p != nil {
		v = *p
	}
	if _, err := tx.Exec(ctx, `insert into ext_plan_progress (tenant_id, element_id, percent, note, member_id)
		values (app_tenant(), $1, $2, $3, $4)`, wpID, v, "SAL "+strconv.Itoa(number)+" annullato", sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "claim_revoked", map[string]any{"number": number, "note": note}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "plan.claim.revoke", EntityType: TypeProgressClaim, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"work_package_id": wpID, "number": number, "note": note}}); err != nil {
		return nil, err
	}
	if err := notifyContacts(ctx, tx, actor, wpID, el.ID, "claim_revoked", map[string]any{"number": number, "key": el.Key}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// RevokeDeliverable annulla l'accettazione di un deliverable: torna da consegnare.
func (s *Service) RevokeDeliverable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*SupplierView, error) {
	el, projectID, wpID, err := s.deliverableOf(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canRevoke(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	if note, err = revokeReason(note); err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `update ext_deliverable set status = 'rejected', revoked_by = $2, revoked_at = now(), revoke_note = $3
		where element_id = $1 and status = 'accepted'`, el.ID, sqlval.Nullable(actor.MemberID), note)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, engine.InvalidCode("validation.projects.revoke_status", "status", "si annulla solo l'accettazione di un deliverable accettato")
	}
	if err := forceState(ctx, tx, el.ID, TypeDeliverable, "Da consegnare"); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "deliverable_revoked", map[string]any{"deliverable": el.Key, "note": note}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "plan.deliverable.revoke", EntityType: TypeDeliverable, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"work_package_id": wpID, "note": note}}); err != nil {
		return nil, err
	}
	if err := notifyContacts(ctx, tx, actor, wpID, el.ID, "deliverable_revoked", map[string]any{"key": el.Key}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// notifyContacts avvisa i contatti del fornitore del work package (tranne chi agisce).
func notifyContacts(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpID, elementID, event string, payload map[string]any) error {
	rows, err := tx.Query(ctx, `select sh.member_id::text from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = $2
		where sh.element_id = $1 and sh.member_id is not null`, wpID, RoleSupplierContact)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var members []string
	for _, id := range ids {
		if id != actor.MemberID {
			members = append(members, id)
		}
	}
	if len(members) == 0 {
		return nil
	}
	payload["event"] = event
	_, err = notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindProject, ElementID: elementID, ActorID: actor.MemberID, Members: members, Payload: payload})
	return err
}
