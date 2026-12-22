package problems

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/problems/internal/problemsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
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
	already, err := problemsql.New(tx).WorkAlreadyLinked(ctx, problemsql.WorkAlreadyLinkedParams{SourceKind: in.Kind, SourceRef: strings.TrimSpace(in.Ref), TargetElementID: &task.ID})
	if err != nil {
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
	if err := insertWorkLink(ctx, tx, actor, id, in.Kind, in.Ref, sub, task); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "problem.work_link", EntityType: "element", EntityID: task.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, problemAudit{Kind: in.Kind, Ref: in.Ref}); err != nil {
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
	link, err := problemsql.New(tx).LinkToUnlink(ctx, strings.TrimSpace(linkID))
	kind, ref, action, app, target := link.SourceKind, link.SourceRef, link.Action, link.ApplicationID, link.TargetElementID
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if action != "work_item" || target == nil {
		return engine.InvalidCode("validation.problems.unlink_not_work", "id", "si toglie solo il collegamento a un lavoro")
	}
	if err := problemsql.New(tx).DeleteLink(ctx, strings.TrimSpace(linkID)); err != nil {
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
		keep, err := problemsql.New(tx).LinkStillHeld(ctx, problemsql.LinkStillHeldParams{Target: *target, App: t, Kind: kind, Ref: ref, Element: elementOf(sub)})
		if err != nil {
			return err
		}
		if keep {
			continue
		}
		if err := problemsql.New(tx).DeleteRaisedFrom(ctx, problemsql.DeleteRaisedFromParams{Source: *target, Target: t, Key: RelRaisedFrom}); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, *target, actor.MemberID, "relation", "removed", nil, relationTarget{Target: t}); err != nil {
			return err
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "problem.work_unlink", EntityType: "element", EntityID: *target,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, problemAudit{Kind: kind, Ref: ref})
}

func elementOf(sub *subject) string {
	if sub == nil {
		return ""
	}
	return sub.element
}
