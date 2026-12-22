package projects

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Cose che nelle schede dei progetti si vedevano ma non si potevano gestire: togliere una richiesta dal
// progetto, modificare un deliverable del fornitore, sapere se una voce del piano si può cambiare.

// CanPlanItem dice se l'attore può modificare il piano del progetto della voce (work package, attività, milestone).
// Lo usano i moduli che agiscono sul work package (le epic) per non ripetere la regola.
func (s *Service) CanPlanItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string) (bool, error) {
	_, projectID, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return false, err
	}
	return CanPlan(ctx, tx, actor, projectID)
}

// ownEpics: le epic che hanno il work package stesso come genitore. Sono le uniche che si staccano a mano: quelle
// che nascono dall'impatto della richiesta appartengono all'impatto.
func ownEpics(ctx context.Context, tx pgx.Tx, wpID string, epics []Ref) ([]string, error) {
	out := []string{}
	if len(epics) == 0 {
		return out, nil
	}
	ids := make([]string, len(epics))
	for i, e := range epics {
		ids[i] = e.ID
	}
	return suppliersql.New(tx).OwnEpics(ctx, suppliersql.OwnEpicsParams{Ids: ids, ParentID: &wpID})
}

// DetachRequest toglie una richiesta dal progetto (chi pianifica il progetto). La richiesta da cui il progetto è
// nato non si toglie se i work package nati dai suoi impatti sono già avviati. I work package nati dagli impatti
// restano nel progetto. Dopo, la richiesta può essere collegata a un altro progetto.
func (s *Service) DetachRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef, requestRef string) error {
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return err
	}
	if ok, err := CanPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return FirstErr(err, engine.ErrForbidden)
	}
	req, err := s.Eng.Get(ctx, tx, actor, requestRef)
	if err != nil {
		return err
	}
	if req.TypeKey != RequestType {
		return engine.ErrNotFound
	}
	linked, err := suppliersql.New(tx).HasRequest(ctx, suppliersql.HasRequestParams{ProjectID: proj.ID, RequestID: req.ID})
	if err != nil {
		return err
	}
	if !linked {
		return engine.NotFound("request", "request", "la richiesta %s non è collegata a questo progetto", req.Key)
	}
	// La richiesta d'origine è la prima collegata (come altrove: requirements, finanza).
	origin, err := suppliersql.New(tx).OriginRequest(ctx, proj.ID)
	if err != nil {
		return err
	}
	if origin == req.ID {
		started, err := suppliersql.New(tx).StartedParts(ctx, suppliersql.StartedPartsParams{ProjectID: proj.ID, RequestID: req.ID})
		if err != nil {
			return err
		}
		if started > 0 {
			return engine.InvalidParamPair("validation.projects.request_origin_started", "request", "count", int(started), "request", req.Key,
				"la richiesta %s ha dato origine al progetto e %d work package nati dai suoi impatti sono già avviati: non si toglie", req.Key, started)
		}
	}
	if err := suppliersql.New(tx).DetachRequest(ctx, suppliersql.DetachRequestParams{ProjectID: proj.ID, RequestID: req.ID}); err != nil {
		return err
	}
	payload := struct {
		Request string `json:"request"`
	}{req.Key}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "project", "request_removed", payload, nil); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, req.ID, actor.MemberID, "project", "detached", struct {
		Project string `json:"project"`
	}{proj.Key}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "project.request_remove", EntityType: TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// DeliverableEdit modifica un deliverable del fornitore: solo i campi indicati; "" toglie la scadenza o la milestone.
type DeliverableEdit struct {
	Title       *string `json:"title"`
	Due         *string `json:"due"`
	MilestoneID *string `json:"milestone_id"`
}

// deliverableChange dice quali campi di un deliverable sono cambiati, per l'audit.
type deliverableChange struct {
	Title       *string `json:"title,omitempty"`
	Due         *string `json:"due,omitempty"`
	MilestoneID *string `json:"milestone_id,omitempty"`
}

// editDeliverableTitle cambia il titolo se presente e diverso (obbligatorio, al massimo 500 caratteri).
func (s *Service) editDeliverableTitle(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in DeliverableEdit, changed *deliverableChange) error {
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
		if len(t) > 500 {
			return engine.TooLong("title", 500, "titolo troppo lungo (massimo 500 caratteri)")
		}
		if t != el.Title {
			if _, err := s.Eng.Update(ctx, tx, SysActor(actor), el.ID, engine.UpdateInput{Version: el.Version, Title: &t}); err != nil {
				return err
			}
			changed.Title = &t
		}
	}
	return nil
}

// editDeliverableDue cambia o toglie la scadenza se presente nella richiesta.
func editDeliverableDue(ctx context.Context, tx pgx.Tx, elementID string, in DeliverableEdit, changed *deliverableChange) error {
	if in.Due != nil {
		if *in.Due == "" {
			if err := suppliersql.New(tx).ClearDue(ctx, elementID); err != nil {
				return err
			}
		} else {
			d, err := calendar.Parse(*in.Due)
			if err != nil {
				return engine.DateInvalid("due", "data non valida, formato AAAA-MM-GG")
			}
			if err := suppliersql.New(tx).SetDue(ctx, suppliersql.SetDueParams{ID: elementID, StartAt: &d}); err != nil {
				return err
			}
		}
		changed.Due = in.Due
	}
	return nil
}

// editDeliverableMilestone collega il deliverable a una milestone del progetto se presente nella richiesta.
func editDeliverableMilestone(ctx context.Context, tx pgx.Tx, elementID, projectID string, in DeliverableEdit, changed *deliverableChange) error {
	if in.MilestoneID != nil {
		milestone, err := milestoneIn(ctx, tx, projectID, *in.MilestoneID)
		if err != nil {
			return err
		}
		if err := suppliersql.New(tx).SetMilestone(ctx, suppliersql.SetMilestoneParams{ElementID: elementID, MilestoneID: milestone}); err != nil {
			return err
		}
		changed.MilestoneID = in.MilestoneID
	}
	return nil
}

// UpdateDeliverable cambia titolo, scadenza e milestone di un deliverable finché non è consegnato né accettato
// (da consegnare o respinto). Lo fa chi pianifica il progetto.
func (s *Service) UpdateDeliverable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in DeliverableEdit) (*SupplierView, error) {
	el, projectID, wpID, err := s.DeliverableOf(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := CanPlan(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
	}
	status, err := suppliersql.New(tx).DeliverableStatus(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if status != "pending" && status != "rejected" {
		return nil, engine.InvalidCode("validation.projects.deliverable_edit_status", "status", "si modifica solo un deliverable ancora da consegnare")
	}
	var changed deliverableChange
	if err := s.editDeliverableTitle(ctx, tx, actor, el, in, &changed); err != nil {
		return nil, err
	}
	if err := editDeliverableDue(ctx, tx, el.ID, in, &changed); err != nil {
		return nil, err
	}
	if err := editDeliverableMilestone(ctx, tx, el.ID, projectID, in, &changed); err != nil {
		return nil, err
	}
	if changed.Title != nil || changed.Due != nil || changed.MilestoneID != nil {
		if err := suppliersql.New(tx).BumpVersion(ctx, suppliersql.BumpVersionParams{ID: el.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "deliverable_edited", DeliverablePayload{el.Key}, nil); err != nil {
			return nil, err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.deliverable.update", EntityType: TypeDeliverable, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, changed); err != nil {
			return nil, err
		}
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// milestoneIn risolve la milestone a cui legare il deliverable: deve stare nello stesso progetto.
// Il riferimento vuoto scioglie il legame.
func milestoneIn(ctx context.Context, tx pgx.Tx, projectID, ref string) (*string, error) {
	if ref == "" {
		return nil, nil
	}
	id := ResolveID(ctx, tx, ref)
	pid, kind, err := ItemProject(ctx, tx, id)
	if err != nil && !errors.Is(err, engine.ErrNotFound) {
		return nil, err
	}
	if err != nil || pid != projectID || kind != TypeMilestone {
		return nil, engine.NotFound("milestone_id", "milestone", "milestone inesistente nel progetto")
	}
	return &id, nil
}
