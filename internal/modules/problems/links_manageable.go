package problems

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Collegare un lavoro che c'è e togliere un collegamento. Stesso permesso di CreateWork.

// workTypes sono i tipi che contano come «lavoro» di un team.
var workTypes = []string{"task", "story", "bug", "epic"}

// LinkWorkInput collega al problema un elemento di lavoro già esistente.
type LinkWorkInput struct {
	Kind    string `json:"kind"`
	Ref     string `json:"ref"`
	Control string `json:"control"`
	Work    string `json:"work"` // id o chiave dell'elemento di lavoro
}

// LinkWork collega al problema un lavoro già creato: stesso risultato di CreateWork, senza crearlo.
func (s *Service) LinkWork(ctx context.Context, tx pgx.Tx, actor engine.Actor, in LinkWorkInput) (*Link, error) {
	if !actor.Has(rbac.ElementWrite) {
		return nil, engine.ErrForbidden
	}
	if strings.TrimSpace(in.Work) == "" {
		return nil, engine.Required("work", "scegli il lavoro da collegare")
	}
	sub, err := s.resolve(ctx, tx, actor, in.Kind, in.Ref, in.Control)
	if err != nil {
		return nil, err
	}
	task, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(in.Work))
	if errors.Is(err, engine.ErrNotFound) {
		return nil, engine.InvalidValue("work", "lavoro inesistente")
	}
	if err != nil {
		return nil, err
	}
	if !slices.Contains(workTypes, task.TypeKey) {
		return nil, engine.InvalidCode("validation.problems.not_work", "work", "si collega un lavoro del team (task, storia, bug o epic)")
	}
	var already bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from problem_links where source_kind = $1 and source_ref = $2 and action = 'work_item' and target_element_id = $3)`,
		in.Kind, strings.TrimSpace(in.Ref), task.ID).Scan(&already); err != nil {
		return nil, err
	}
	if already {
		return nil, engine.InvalidCode("validation.problems.already_linked", "work", "questo lavoro è già collegato al problema")
	}
	if err := s.ensureRelation(ctx, tx); err != nil {
		return nil, err
	}
	for _, target := range []string{sub.app, sub.element} {
		if target == "" || target == task.ID {
			continue
		}
		if err := relate(ctx, tx, actor, task.ID, target); err != nil {
			return nil, err
		}
	}
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into problem_links (tenant_id, id, source_kind, source_ref, source_label, application_id, action, target_element_id, target_ref, target_label, created_by)
		values (app_tenant(), $1, $2, $3, $4, $5, 'work_item', $6, $7, $8, $9)`,
		id, in.Kind, strings.TrimSpace(in.Ref), clip.TrimmedRunes(sub.label, 300), sqlval.NullableTrim(sub.app), task.ID, task.Key, clip.TrimmedRunes(task.Title, 500), sqlval.NullableTrim(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "problem.work_link", EntityType: "element", EntityID: task.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"kind": in.Kind, "ref": in.Ref}}); err != nil {
		return nil, err
	}
	now := s.Now()
	return &Link{ID: id, Action: "work_item", Ref: task.Key, Label: task.Title, Element: task.Key, Status: task.State, At: &now}, nil
}

// UnlinkWork toglie un collegamento a un lavoro. Il lavoro non si cancella e non si chiude: smette
// solo di risultare nato da questo problema (la relazione «nasce da» con l'applicazione o il
// requisito cade se nessun altro problema lo collega a quello). Si toglie solo ciò che si è
// registrato qui: eccezioni, override e pull request vivono nei loro moduli.
func (s *Service) UnlinkWork(ctx context.Context, tx pgx.Tx, actor engine.Actor, linkID string) error {
	if !actor.Has(rbac.ElementWrite) {
		return engine.ErrForbidden
	}
	var kind, ref, action string
	var app, target *string
	err := tx.QueryRow(ctx, `select source_kind, source_ref, action, application_id::text, target_element_id::text from problem_links where id::text = $1`,
		strings.TrimSpace(linkID)).Scan(&kind, &ref, &action, &app, &target)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if action != "work_item" || target == nil {
		return engine.InvalidCode("validation.problems.unlink_not_work", "id", "si toglie solo il collegamento a un lavoro")
	}
	if _, err := tx.Exec(ctx, `delete from problem_links where id::text = $1`, strings.TrimSpace(linkID)); err != nil {
		return err
	}
	// Relazioni «nasce da»: restano solo se un altro collegamento le tiene in piedi.
	var sub *subject
	if sub, err = s.resolve(ctx, tx, actor, kind, ref, ""); err != nil {
		sub = nil // il problema può non esserci più: le relazioni con l'applicazione si tolgono lo stesso
	}
	targets := []string{}
	if app != nil {
		targets = append(targets, *app)
	}
	if sub != nil && sub.element != "" {
		targets = append(targets, sub.element)
	}
	for _, t := range targets {
		var keep bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from problem_links where target_element_id::text = $1 and (application_id::text = $2
			or (source_kind = $3 and source_ref = $4 and $2 = $5)))`, *target, t, kind, ref, elementOf(sub)).Scan(&keep); err != nil {
			return err
		}
		if keep {
			continue
		}
		if _, err := tx.Exec(ctx, `delete from relations where source_id::text = $1 and target_id::text = $2
			and type_id in (select id from relation_types where key = $3)`, *target, t, RelRaisedFrom); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, *target, actor.MemberID, "relation", "removed", nil, map[string]any{"target": t}); err != nil {
			return err
		}
	}
	return audit.Append(ctx, tx, audit.Event{Action: "problem.work_unlink", EntityType: "element", EntityID: *target,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"kind": kind, "ref": ref}})
}

func elementOf(sub *subject) string {
	if sub == nil {
		return ""
	}
	return sub.element
}
