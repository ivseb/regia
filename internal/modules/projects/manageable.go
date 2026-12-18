package projects

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Cose che nelle schede dei progetti si vedevano ma non si potevano gestire: togliere una richiesta dal
// progetto, modificare un deliverable del fornitore, sapere se una voce del piano si può cambiare.

// CanPlanItem dice se l'attore può modificare il piano del progetto della voce (work package, attività, milestone).
// Lo usano i moduli che agiscono sul work package (le epic) per non ripetere la regola.
func (s *Service) CanPlanItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string) (bool, error) {
	_, projectID, err := s.item(ctx, tx, actor, itemRef)
	if err != nil {
		return false, err
	}
	return canPlan(ctx, tx, actor, projectID)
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
	rows, err := tx.Query(ctx, `select id::text from elements where id = any($1::uuid[]) and parent_id = $2`, ids, wpID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// DetachRequest toglie una richiesta dal progetto (chi pianifica il progetto). La richiesta da cui il progetto è
// nato non si toglie se i work package nati dai suoi impatti sono già avviati. I work package nati dagli impatti
// restano nel progetto. Dopo, la richiesta può essere collegata a un altro progetto.
func (s *Service) DetachRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef, requestRef string) error {
	proj, err := s.project(ctx, tx, actor, projectRef)
	if err != nil {
		return err
	}
	if ok, err := canPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return firstErr(err, engine.ErrForbidden)
	}
	req, err := s.eng.Get(ctx, tx, actor, requestRef)
	if err != nil {
		return err
	}
	if req.TypeKey != RequestType {
		return engine.ErrNotFound
	}
	var linked bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from project_requests where project_id = $1 and request_id = $2)`, proj.ID, req.ID).Scan(&linked); err != nil {
		return err
	}
	if !linked {
		return engine.NotFound("request", "request", "la richiesta %s non è collegata a questo progetto", req.Key)
	}
	// La richiesta d'origine è la prima collegata (come altrove: requirements, finanza).
	var origin string
	if err := tx.QueryRow(ctx, `select request_id::text from project_requests where project_id = $1 order by created_at, request_id limit 1`, proj.ID).Scan(&origin); err != nil {
		return err
	}
	if origin == req.ID {
		var started int
		if err := tx.QueryRow(ctx, `select count(*) from ext_work_package w
			join ext_impact x on x.tenant_id = w.tenant_id and x.element_id = coalesce(w.impact_id, w.restart_impact_id) and x.request_id = $2
			join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
			left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			where w.project_id = $1 and coalesce(o.category, '') in ('in_progress', 'done')`, proj.ID, req.ID).Scan(&started); err != nil {
			return err
		}
		if started > 0 {
			return engine.InvalidParams("validation.projects.request_origin_started", "request", map[string]any{"count": started, "request": req.Key},
				"la richiesta %s ha dato origine al progetto e %d work package nati dai suoi impatti sono già avviati: non si toglie", req.Key, started)
		}
	}
	if _, err := tx.Exec(ctx, `delete from project_requests where project_id = $1 and request_id = $2`, proj.ID, req.ID); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "project", "request_removed", map[string]any{"request": req.Key}, nil); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, req.ID, actor.MemberID, "project", "detached", map[string]any{"project": proj.Key}, nil); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "project.request_remove", EntityType: TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"request": req.Key}})
}

// DeliverableEdit modifica un deliverable del fornitore: solo i campi indicati; "" toglie la scadenza o la milestone.
type DeliverableEdit struct {
	Title       *string `json:"title"`
	Due         *string `json:"due"`
	MilestoneID *string `json:"milestone_id"`
}

// UpdateDeliverable cambia titolo, scadenza e milestone di un deliverable finché non è consegnato né accettato
// (da consegnare o respinto). Lo fa chi pianifica il progetto.
func (s *Service) UpdateDeliverable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in DeliverableEdit) (*SupplierView, error) {
	el, projectID, wpID, err := s.deliverableOf(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	var status string
	if err := tx.QueryRow(ctx, "select status from ext_deliverable where element_id = $1", el.ID).Scan(&status); err != nil {
		return nil, err
	}
	if status != "pending" && status != "rejected" {
		return nil, engine.InvalidCode("validation.projects.deliverable_edit_status", "status", "si modifica solo un deliverable ancora da consegnare")
	}
	changed := map[string]any{}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
		if len(t) > 500 {
			return nil, engine.TooLong("title", 500, "titolo troppo lungo (massimo 500 caratteri)")
		}
		if t != el.Title {
			if _, err := s.eng.Update(ctx, tx, sysActor(actor), el.ID, engine.UpdateInput{Version: el.Version, Title: &t}); err != nil {
				return nil, err
			}
			changed["title"] = t
		}
	}
	if in.Due != nil {
		if *in.Due == "" {
			if _, err := tx.Exec(ctx, "update elements set start_at = null, due_at = null where id = $1", el.ID); err != nil {
				return nil, err
			}
		} else {
			d, err := calendar.Parse(*in.Due)
			if err != nil {
				return nil, engine.DateInvalid("due", "data non valida, formato AAAA-MM-GG")
			}
			if _, err := tx.Exec(ctx, "update elements set start_at = $2, due_at = $2 where id = $1", el.ID, d); err != nil {
				return nil, err
			}
		}
		changed["due"] = *in.Due
	}
	if in.MilestoneID != nil {
		var milestone any
		if *in.MilestoneID != "" {
			id := resolveID(ctx, tx, *in.MilestoneID)
			pid, kind, err := itemProject(ctx, tx, id)
			if err != nil && !errors.Is(err, engine.ErrNotFound) {
				return nil, err
			}
			if err != nil || pid != projectID || kind != TypeMilestone {
				return nil, engine.NotFound("milestone_id", "milestone", "milestone inesistente nel progetto")
			}
			milestone = id
		}
		if _, err := tx.Exec(ctx, "update ext_deliverable set milestone_id = $2 where element_id = $1", el.ID, milestone); err != nil {
			return nil, err
		}
		changed["milestone_id"] = *in.MilestoneID
	}
	if len(changed) > 0 {
		if _, err := tx.Exec(ctx, "update elements set version = version + 1, updated_by = $2 where id = $1", el.ID, sqlval.Nullable(actor.MemberID)); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "deliverable_edited", map[string]any{"deliverable": el.Key}, nil); err != nil {
			return nil, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "plan.deliverable.update", EntityType: TypeDeliverable, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: changed}); err != nil {
			return nil, err
		}
	}
	return s.Supplier(ctx, tx, actor, wpID)
}
