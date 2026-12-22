package supplier

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/plan"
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
	return core.CanDecide(ctx, tx, actor, projectID)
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
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != core.TypeProgressClaim {
		return nil, engine.ErrNotFound
	}
	q := changesql.New(tx)
	claim, err := q.Claim(ctx, el.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if ok, err := canRevoke(ctx, tx, actor, claim.ProjectID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	if note, err = revokeReason(note); err != nil {
		return nil, err
	}
	count, err := q.RevokeClaim(ctx, changesql.RevokeClaimParams{ElementID: el.ID, RevokedBy: sqlval.OptionalString(actor.MemberID), RevokeNote: note})
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, engine.InvalidCode("validation.projects.revoke_status", "status", "si annulla solo l'accettazione di un SAL accettato")
	}
	if err := plan.ForceState(ctx, tx, el.ID, core.TypeProgressClaim, "Respinto"); err != nil {
		return nil, err
	}
	// L'avanzamento dai SAL che restano entra nello storico, come all'accettazione: senza, il work
	// package mostrerebbe ancora la percentuale del SAL annullato.
	wpID, number := claim.WorkPackageID, int(claim.Number)
	p, err := readClaimProgress(ctx, tx, wpID)
	if err != nil {
		return nil, err
	}
	v := 0.0
	if p != nil {
		v = *p
	}
	if err := q.RecordProgress(ctx, changesql.RecordProgressParams{ElementID: wpID, Percent: v,
		Note: "SAL " + strconv.Itoa(number) + " annullato", MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	activity := struct {
		Number int    `json:"number"`
		Note   string `json:"note"`
	}{Number: number, Note: note}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "claim_revoked", activity, nil); err != nil {
		return nil, err
	}
	payload := RevocationAudit{WorkPackageID: wpID, Number: &number, Note: note}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.claim.revoke", EntityType: core.TypeProgressClaim, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	notice := RevocationNotice{Event: "claim_revoked", Number: &number, Key: el.Key}
	if err := notifyContacts(ctx, tx, actor, wpID, el.ID, notice); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// RevokeDeliverable annulla l'accettazione di un deliverable: torna da consegnare.
func (s *Service) RevokeDeliverable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*SupplierView, error) {
	el, projectID, wpID, err := s.DeliverableOf(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canRevoke(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	if note, err = revokeReason(note); err != nil {
		return nil, err
	}
	count, err := changesql.New(tx).RevokeDeliverable(ctx, changesql.RevokeDeliverableParams{
		ElementID: el.ID, RevokedBy: sqlval.OptionalString(actor.MemberID), RevokeNote: note})
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, engine.InvalidCode("validation.projects.revoke_status", "status", "si annulla solo l'accettazione di un deliverable accettato")
	}
	if err := plan.ForceState(ctx, tx, el.ID, core.TypeDeliverable, "Da consegnare"); err != nil {
		return nil, err
	}
	activity := struct {
		Deliverable string `json:"deliverable"`
		Note        string `json:"note"`
	}{Deliverable: el.Key, Note: note}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "deliverable_revoked", activity, nil); err != nil {
		return nil, err
	}
	payload := RevocationAudit{WorkPackageID: wpID, Note: note}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.deliverable.revoke", EntityType: core.TypeDeliverable, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	notice := RevocationNotice{Event: "deliverable_revoked", Key: el.Key}
	if err := notifyContacts(ctx, tx, actor, wpID, el.ID, notice); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// RevocationAudit è il contenuto della riga di registro scritta alla revoca di una modifica contrattuale.
type RevocationAudit struct {
	WorkPackageID string `json:"work_package_id"`
	Number        *int   `json:"number,omitempty"`
	Note          string `json:"note"`
}

// RevocationNotice è l'avviso ai contatti del fornitore per la revoca di una modifica contrattuale.
type RevocationNotice struct {
	Event  string `json:"event"`
	Number *int   `json:"number,omitempty"`
	Key    string `json:"key"`
}

// notifyContacts avvisa i contatti del fornitore del work package (tranne chi agisce).
func notifyContacts(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpID, elementID string, payload RevocationNotice) error {
	ids, err := changesql.New(tx).SupplierContacts(ctx, changesql.SupplierContactsParams{ElementID: &wpID, RoleKey: core.RoleSupplierContact})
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
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindProject, ElementID: elementID, ActorID: actor.MemberID, Members: members}, payload)
	return err
}
