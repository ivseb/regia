package approval

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
)

// «Ritira la richiesta di approvazione» (verifica di usabilità, B1).
//
// Un'approvazione chiesta per errore, o con dati sbagliati, prima si poteva solo aspettare: l'unica
// uscita era la decisione dell'approvatore. Ora chi l'ha chiesta la ritira, e con lui chi segue la
// richiesta per il demand management e il PMO; per i budget e i trasferimenti anche la finanza. La
// motivazione è obbligatoria e resta nella storia, nel registro e nell'avviso a chi doveva decidere.
// La richiesta di approvazione si chiude come annullata («cancelled», lo stesso stato che usano le
// change request) e i passi ancora aperti diventano «saltati». Poi:
//   - una richiesta di fase (stage gate) torna alla fase da cui era entrata in approvazione
//     (engine.StepBack);
//   - un budget torna in bozza e un trasferimento risulta ritirato: ci pensa il modulo, con la
//     reazione registrata per il soggetto (OnClose) e l'esito «cancelled».

// withdrawable sono i soggetti che si ritirano da qui; gli altri hanno i loro comandi (change request,
// deroghe, timesheet…).
var withdrawable = map[string]bool{"stage_gate": true, "budget": true, "budget_transfer": true, "kb_document": true}

// withdrawRoles sono i ruoli sulla richiesta che possono ritirare l'approvazione di qualcun altro.
var withdrawRoles = []string{"demand_manager", "pmo"}

type withdrawInfo struct {
	id, elementID, status, subject, stage, requestedBy string
}

func loadWithdraw(ctx context.Context, tx pgx.Tx, requestID string, lock bool) (withdrawInfo, error) {
	var w withdrawInfo
	if !engine.IsUUID(requestID) {
		return w, engine.ErrNotFound
	}
	q := `select id::text, coalesce(element_id::text, ''), status, subject, stage, coalesce(requested_by::text, '')
		from approval_requests where id = $1`
	if lock {
		q += ` for update`
	}
	err := tx.QueryRow(ctx, q, requestID).Scan(&w.id, &w.elementID, &w.status, &w.subject, &w.stage, &w.requestedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return w, engine.ErrNotFound
	}
	return w, err
}

// mayWithdraw: chi l'ha chiesta, il demand manager e il PMO della richiesta, l'amministratore; per
// budget e trasferimenti anche chi gestisce la finanza.
func mayWithdraw(ctx context.Context, tx pgx.Tx, actor engine.Actor, w withdrawInfo) (bool, error) {
	if !withdrawable[w.subject] || w.status != "pending" {
		return false, nil
	}
	if (w.requestedBy != "" && w.requestedBy == actor.MemberID) || actor.Has(permTenantAdmin) {
		return true, nil
	}
	if w.subject != "stage_gate" && actor.Has("finance.write") {
		return true, nil
	}
	if w.elementID == "" || actor.MemberID == "" {
		return false, nil
	}
	return engine.HasRole(ctx, tx, w.elementID, actor.MemberID, withdrawRoles)
}

// Withdraw ritira una richiesta di approvazione in attesa (vedi sopra).
func (s *Service) Withdraw(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, reason string) error {
	reason = strings.TrimSpace(reason)
	w, err := loadWithdraw(ctx, tx, requestID, true)
	if err != nil {
		return err
	}
	if w.elementID != "" && !(w.requestedBy != "" && w.requestedBy == actor.MemberID) { // chi l'ha chiesta la vede (L9)
		if ok, err := s.eng.CanRead(ctx, tx, actor, w.elementID); err != nil || !ok {
			if err != nil {
				return err
			}
			return engine.ErrNotFound
		}
	}
	if w.status != "pending" {
		return ErrNotPending
	}
	if !withdrawable[w.subject] {
		return engine.InvalidCode("validation.approval.withdraw_subject", "request", "questa approvazione non si ritira da qui: usa il comando della sua pagina")
	}
	ok, err := mayWithdraw(ctx, tx, actor, w)
	if err != nil {
		return err
	}
	if !ok {
		return engine.ErrForbidden
	}
	if reason == "" {
		return engine.Required("reason", "scrivi perché ritiri la richiesta di approvazione: resta nella storia")
	}
	// Chi doveva decidere adesso: riceve l'avviso del ritiro (lo si legge prima di chiudere i passi).
	var members, groups, bodies []string
	if err := tx.QueryRow(ctx, `select
		coalesce(array_agg(distinct a.member_id::text) filter (where a.member_id is not null), '{}'),
		coalesce(array_agg(distinct a.group_id::text) filter (where a.group_id is not null), '{}'),
		coalesce(array_agg(distinct a.body_id::text) filter (where a.body_id is not null), '{}')
		from approval_step_assignees a
		join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id
		where st.request_id = $1 and st.decision = 'pending'`, w.id).Scan(&members, &groups, &bodies); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update approval_requests set status = 'cancelled', closed_at = now() where id = $1`, w.id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update approval_steps set decision = 'skipped', comment = $2 where request_id = $1 and decision = 'pending'`, w.id, reason); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "select approval_refresh_assignees($1)", w.id); err != nil {
		return err
	}
	back := ""
	// Il documento in revisione (kb_document, L9) torna alla fase da cui è partito, come il cancello di fase.
	if w.subject == "stage_gate" && w.elementID != "" {
		if back, err = s.eng.StepBack(ctx, tx, actor, w.elementID, w.stage, reason); err != nil {
			return err
		}
	}
	if w.subject == "kb_document" && w.elementID != "" {
		if back, err = s.eng.StepBackNotify(ctx, tx, actor, w.elementID, w.stage, reason); err != nil {
			return err
		}
	}
	if w.elementID != "" {
		added := map[string]any{"request_id": w.id, "stage": w.stage, "reason": reason}
		if back != "" {
			added["to"] = back
		}
		if err := engine.AddActivity(ctx, tx, w.elementID, actor.MemberID, "approval", "withdrawn", added, nil); err != nil {
			return err
		}
	}
	if len(members)+len(groups)+len(bodies) > 0 {
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: w.elementID, ActorID: actor.MemberID,
			Members: members, Groups: groups, Bodies: bodies, Payload: map[string]any{"event": "withdrawn", "request_id": w.id, "stage": w.stage, "reason": reason}}); err != nil {
			return err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "approval.withdraw", EntityType: "approval_request", EntityID: w.id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"element_id": w.elementID, "stage": w.stage, "subject": w.subject, "reason": reason, "back_to": back}}); err != nil {
		return err
	}
	if fn, ok := s.closers[w.subject]; ok {
		return fn(ctx, tx, actor, w.id, "cancelled", reason)
	}
	return nil
}

// fillWithdraw dice, per le richieste in attesa, se chi guarda può ritirarle.
func (s *Service) fillWithdraw(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqs []RequestView, subjects, requesters map[string]string, elementID string) error {
	for i := range reqs {
		if reqs[i].Status != "pending" {
			continue
		}
		ok, err := mayWithdraw(ctx, tx, actor, withdrawInfo{id: reqs[i].ID, elementID: elementID, status: reqs[i].Status,
			subject: subjects[reqs[i].ID], stage: reqs[i].Stage, requestedBy: requesters[reqs[i].ID]})
		if err != nil {
			return err
		}
		reqs[i].CanWithdraw = ok
	}
	return nil
}
