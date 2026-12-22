package supplier

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// DeliverableInput crea un deliverable del work package (chi pianifica).
type DeliverableInput struct {
	Title       string `json:"title"`
	Due         string `json:"due"`
	MilestoneID string `json:"milestone_id"`
}

// deliverableDue legge la scadenza del nuovo deliverable (nil se non indicata).
func deliverableDue(in DeliverableInput) (*time.Time, error) {
	var due *time.Time
	if in.Due != "" {
		d, err := calendar.Parse(in.Due)
		if err != nil {
			return nil, engine.DateInvalid("due", "data non valida, formato AAAA-MM-GG")
		}
		due = &d
	}
	return due, nil
}

// deliverableMilestone risolve la milestone a cui collegare il deliverable (nil se non indicata); deve essere del progetto.
func deliverableMilestone(ctx context.Context, tx pgx.Tx, projectID string, in DeliverableInput) (*string, error) {
	var milestone *string
	if in.MilestoneID != "" {
		id := plan.ResolveID(ctx, tx, in.MilestoneID)
		pid, kind, err := core.ItemProject(ctx, tx, id)
		if err != nil && !errors.Is(err, engine.ErrNotFound) {
			return nil, err
		}
		if err != nil || pid != projectID || kind != core.TypeMilestone {
			return nil, engine.NotFound("milestone_id", "milestone", "milestone inesistente nel progetto")
		}
		milestone = &id
	}
	return milestone, nil
}

// CreateDeliverable aggiunge un deliverable a un work package del fornitore. Lo può fare chi pianifica il
// progetto o chi segue quella parte; il titolo è obbligatorio.
func (s *Service) CreateDeliverable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in DeliverableInput) (*SupplierView, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanPlan(ctx, tx, actor, projectID); err != nil {
		return nil, err
	} else if !ok {
		if own, err := followsOwnPart(ctx, tx, actor, projectID, el.ID); err != nil || !own {
			return nil, core.FirstErr(err, engine.ErrForbidden)
		}
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	due, err := deliverableDue(in)
	if err != nil {
		return nil, err
	}
	milestone, err := deliverableMilestone(ctx, tx, projectID, in)
	if err != nil {
		return nil, err
	}
	d, err := s.Eng.Create(ctx, tx, core.SysActor(actor), engine.CreateInput{SpaceKey: core.SpaceKey, TypeKey: core.TypeDeliverable, Title: title,
		ParentID: el.ID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if due != nil {
		if err := suppliersql.New(tx).SetDue(ctx, suppliersql.SetDueParams{ID: d.ID, StartAt: due}); err != nil {
			return nil, err
		}
	}
	if err := suppliersql.New(tx).AddDeliverable(ctx, suppliersql.AddDeliverableParams{ElementID: d.ID, ProjectID: projectID, WorkPackageID: &el.ID, MilestoneID: milestone}); err != nil {
		return nil, err
	}
	if _, err := s.Eng.StartProcess(ctx, tx, core.SysActor(actor), d); err != nil {
		return nil, err
	}
	if err := shareContacts(ctx, tx, el.ID, d.ID); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "supplier", "deliverable", core.DeliverablePayload{Deliverable: d.Key}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.deliverable.create", EntityType: core.TypeDeliverable, EntityID: d.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		WorkPackageID string `json:"work_package_id"`
	}{el.ID}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, el.ID)
}

// DeliverableOf trova il deliverable e il suo work package.
func (s *Service) DeliverableOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, string, string, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, "", "", err
	}
	if el.TypeKey != core.TypeDeliverable {
		return nil, "", "", engine.ErrNotFound
	}
	parents, err := suppliersql.New(tx).DeliverableParents(ctx, el.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", "", engine.ErrNotFound
		}
		return nil, "", "", err
	}
	if parents.WorkPackageID == nil {
		// Documento del piano documentale: lo stato segue la sua pagina (modulo pianodoc), non si consegna a mano.
		return nil, "", "", engine.InvalidCode("validation.projects.deliverable_internal", "ref", "lo stato di un documento del piano segue la sua pagina")
	}
	return el, parents.ProjectID, *parents.WorkPackageID, nil
}

// Deliver consegna il deliverable (contatto del fornitore, se il work package lo prevede, o PM).
func (s *Service) Deliver(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*SupplierView, error) {
	el, projectID, wpID, err := s.DeliverableOf(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	_, declare, _, err := supplierRights(ctx, tx, actor, projectID, wpID)
	if err != nil {
		return nil, err
	}
	if !declare {
		if own, err := followsOwnPart(ctx, tx, actor, projectID, wpID); err != nil || !own {
			return nil, core.FirstErr(err, engine.ErrForbidden)
		}
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	tag, err := suppliersql.New(tx).Deliver(ctx, suppliersql.DeliverParams{ElementID: el.ID, DeliveredBy: sqlval.OptionalString(actor.MemberID), DeliveryNote: strings.TrimSpace(note)})
	if err != nil {
		return nil, err
	}
	if tag == 0 {
		return nil, engine.InvalidCode("validation.projects.deliverable_status", "status", "si consegna solo un deliverable da consegnare o respinto")
	}
	if err := plan.ForceState(ctx, tx, el.ID, core.TypeDeliverable, "Consegnato"); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "delivered", core.DeliveryPayload{Deliverable: el.Key, Note: note}, nil); err != nil {
		return nil, err
	}
	if err := s.NotifyPM(ctx, tx, actor, projectID, el.ID, "deliverable_delivered", &core.DeliveryNotice{Deliverable: el.Key}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "plan.deliverable.deliver", EntityType: core.TypeDeliverable, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// DecideDeliverable accetta o respinge il deliverable consegnato (il PM o il PMO, canDecide).
// Respinto, torna da consegnare.
func (s *Service) DecideDeliverable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, outcome, note string) (*SupplierView, error) {
	el, projectID, wpID, err := s.DeliverableOf(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanDecide(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	if outcome != "accepted" && outcome != "rejected" {
		return nil, engine.InvalidValue("outcome", "esito non ammesso (accepted, rejected)")
	}
	if outcome == "rejected" && strings.TrimSpace(note) == "" {
		return nil, engine.InvalidCode("validation.projects.reason_required", "note", "spiega al fornitore perché il deliverable è respinto")
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	tag, err := suppliersql.New(tx).DecideDeliverable(ctx, suppliersql.DecideDeliverableParams{ElementID: el.ID, Status: outcome, DecidedBy: sqlval.OptionalString(actor.MemberID), DecisionNote: strings.TrimSpace(note)})
	if err != nil {
		return nil, err
	}
	if tag == 0 {
		return nil, engine.InvalidCode("validation.projects.deliverable_status", "status", "si decide solo un deliverable consegnato")
	}
	state := "Accettato"
	if outcome == "rejected" {
		state = "Da consegnare"
	}
	if err := plan.ForceState(ctx, tx, el.ID, core.TypeDeliverable, state); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "deliverable_"+outcome, core.DeliveryPayload{Deliverable: el.Key, Note: note}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.deliverable." + outcome, EntityType: core.TypeDeliverable, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.DecisionPayload{Note: note}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// SupplierCancelled: «Ritira» sul SAL dichiarato o «Annulla» sul deliverable, dal processo.
func SupplierCancelled(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	if el.TypeKey == core.TypeProgressClaim {
		err := suppliersql.New(tx).WithdrawClaim(ctx, el.ID)
		return err
	}
	err := suppliersql.New(tx).CancelDeliverable(ctx, el.ID)
	return err
}

// NotifyPM avvisa i PM del progetto (SAL dichiarato, deliverable consegnato). Se il progetto non ha
// un PM l'avviso va al PMO del progetto: altrimenti non lo saprebbe nessuno.
func (s *Service) NotifyPM(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, elementID, event string, payload interface{ SetEvent(string, bool) }) error {
	holders := func(role string) (members, groups []string, err error) {
		rows, err := suppliersql.New(tx).RoleHolders(ctx, suppliersql.RoleHoldersParams{ElementID: &projectID, Key: &role})
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			m, g := row.MemberID, row.GroupID
			if m != nil {
				members = append(members, *m)
			}
			if g != nil {
				groups = append(groups, *g)
			}
		}
		return members, groups, nil
	}
	members, groups, err := holders("project_manager")
	if err != nil {
		return err
	}
	noPM := len(members) == 0 && len(groups) == 0
	if noPM {
		if members, groups, err = holders("pmo"); err != nil {
			return err
		}

	}
	if len(members) == 0 && len(groups) == 0 {
		return nil
	}
	payload.SetEvent(event, noPM)
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindProject, ElementID: elementID, ActorID: actor.MemberID, Members: members, Groups: groups}, payload)
	return err
}
