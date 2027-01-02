package approval

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/engine/notify"
	"regia/internal/engine/visibility"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
)

// «Ritira la richiesta di approvazione».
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
var withdrawable = map[string]bool{"stage_gate": true, "budget": true, "budget_transfer": true, "kb_document": true, SubjectCampaign: true}

// SubjectCampaign è l'approvazione di tutte le richieste di una campagna insieme: non ha un elemento, ha il titolo della campagna.
const SubjectCampaign = "campaign"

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
	q := approvalsql.New(tx)
	var row approvalsql.WithdrawRequestRow
	var err error
	if lock {
		var locked approvalsql.WithdrawRequestLockedRow
		locked, err = q.WithdrawRequestLocked(ctx, requestID)
		row = approvalsql.WithdrawRequestRow(locked)
	} else {
		row, err = q.WithdrawRequest(ctx, requestID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return w, engine.ErrNotFound
	}
	return withdrawInfo{id: row.ID, elementID: row.ElementID, status: row.Status, subject: row.Subject, stage: row.Stage, requestedBy: row.RequestedBy}, err
}

// mayWithdraw: chi l'ha chiesta, il demand manager e il PMO della richiesta, l'amministratore; per
// budget e trasferimenti anche chi gestisce la finanza, per una campagna chi gestisce le campagne.
func mayWithdraw(ctx context.Context, tx pgx.Tx, actor engine.Actor, w withdrawInfo) (bool, error) {
	if !withdrawable[w.subject] || w.status != "pending" {
		return false, nil
	}
	if (w.requestedBy != "" && w.requestedBy == actor.MemberID) || actor.Has(permTenantAdmin) {
		return true, nil
	}
	if w.subject == SubjectCampaign {
		return actor.Has(rbac.DemandCampaigns), nil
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
	if err := s.checkRequestVisible(ctx, tx, actor, w); err != nil {
		return err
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
	return s.withdraw(ctx, tx, actor, w, reason)
}

// WithdrawWithElement ritira una richiesta perché il lavoro di cui parla è stato annullato: non c'è più niente da decidere. Lo
// chiama il modulo che la possiede, dopo un passaggio che la persona poteva fare; se nel frattempo è stata decisa non fa niente.
func (s *Service) WithdrawWithElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, reason string) error {
	w, err := loadWithdraw(ctx, tx, requestID, true)
	if err != nil || w.status != "pending" {
		return err
	}
	return s.withdraw(ctx, tx, actor, w, reason)
}

// withdraw chiude la richiesta come annullata, avvisa chi doveva decidere e lascia al modulo il resto.
func (s *Service) withdraw(ctx context.Context, tx pgx.Tx, actor engine.Actor, w withdrawInfo, reason string) error {
	// Chi doveva decidere adesso: riceve l'avviso del ritiro (lo si legge prima di chiudere i passi).
	q := approvalsql.New(tx)
	assignees, err := q.PendingAssignees(ctx, w.id)
	if err != nil {
		return err
	}
	members, groups, bodies := assignees.Members, assignees.Groups, assignees.Bodies
	if err := q.CancelRequest(ctx, w.id); err != nil {
		return err
	}
	if err := q.SkipPendingWithReason(ctx, approvalsql.SkipPendingWithReasonParams{RequestID: w.id, Reason: &reason}); err != nil {
		return err
	}
	if err := q.RefreshAssignees(ctx, w.id); err != nil {
		return err
	}
	back, err := s.stepBackWithdrawn(ctx, tx, actor, w, reason)
	if err != nil {
		return err
	}
	if w.elementID != "" {
		added := withdrawnActivity{RequestID: w.id, Stage: w.stage, Reason: reason, To: back}
		if err := engine.AddActivity(ctx, tx, w.elementID, actor.MemberID, "approval", "withdrawn", added, nil); err != nil {
			return err
		}
	}
	if len(members)+len(groups)+len(bodies) > 0 {
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: w.elementID, ActorID: actor.MemberID,
			Members: members, Groups: groups, Bodies: bodies},
			withdrawnNotice{Event: "withdrawn", RequestID: w.id, Stage: w.stage, Reason: reason}); err != nil {
			return err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.withdraw", EntityType: "approval_request", EntityID: w.id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		withdrawPayload{ElementID: w.elementID, Stage: w.stage, Subject: w.subject, Reason: reason, BackTo: back}); err != nil {
		return err
	}
	if fn, ok := s.closers[w.subject]; ok {
		return visibility.WithFullView(ctx, tx, func() error { return fn(ctx, tx, actor, w.id, "cancelled", reason) })
	}
	return nil
}

// stepBackWithdrawn riporta l'elemento alla fase da cui era partita la richiesta ritirata e restituisce la fase (vuota se non serve).
func (s *Service) stepBackWithdrawn(ctx context.Context, tx pgx.Tx, actor engine.Actor, w withdrawInfo, reason string) (back string, err error) {
	// Il documento in revisione (kb_document) torna alla fase da cui è partito, come il cancello di fase.
	if w.subject == "stage_gate" && w.elementID != "" {
		if back, err = s.eng.StepBack(ctx, tx, actor, w.elementID, w.stage, reason); err != nil {
			return back, err
		}
	}
	if w.subject == "kb_document" && w.elementID != "" {
		if back, err = s.eng.StepBackNotify(ctx, tx, actor, w.elementID, w.stage, reason); err != nil {
			return back, err
		}
	}
	return back, nil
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
