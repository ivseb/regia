package release

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/plansql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// PlanRelease pianifica un rilascio. Se la pipeline ha già dichiarato la stessa versione, il
// piano si aggancia subito.
func (s *Service) PlanRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, in plan.PlanInput) (*ReleaseDetail, error) {
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	version := core.Clip(strings.TrimSpace(in.Version), 200)
	if version == "" {
		return nil, engine.Required("version", "indica la versione o il nome del rilascio")
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	appID, err := deploy.AppByRef(ctx, tx, in.Application)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Application) != "" && appID == "" {
		return nil, engine.NotFound("application", "application", "applicazione inesistente: %s", in.Application)
	}
	// L'applicazione riservata che chi pianifica non vede non esiste: neanche per pianificarci un rilascio.
	if err := core.AppReadable(ctx, tx, appID); err != nil {
		return nil, err
	}
	q := plansql.New(tx)
	spaceID, err := planSpaceID(ctx, q, in.Space)
	if err != nil {
		return nil, err
	}
	svcID, appID, err := planServiceID(ctx, q, in.Service, appID)
	if err != nil {
		return nil, err
	}
	if err := core.AppReadable(ctx, tx, appID); err != nil {
		return nil, err
	}
	if appID == "" && spaceID == "" {
		return nil, engine.Required("application", "indica l'applicazione o lo spazio del rilascio")
	}
	env, err := plan.PlanEnv(ctx, tx, in.Environment, st)
	if err != nil {
		return nil, err
	}
	plannedFor, err := plan.PlanDate(in.PlannedFor)
	if err != nil {
		return nil, err
	}
	note, err := plan.PlanNote(in.Note)
	if err != nil {
		return nil, err
	}
	winStart, winEnd, err := plan.PlanWindow(in.WindowStart, in.WindowEnd)
	if err != nil {
		return nil, err
	}
	changeID, number, err := s.PlanChangeOf(ctx, tx, actor, in.Change, in.Request, appID, st)
	if err != nil {
		return nil, err
	}
	id, err := s.OpenPlan(ctx, tx, actor, plan.NewPlan{Version: version, App: appID, Space: spaceID, Service: svcID, Env: env, Change: changeID, Number: number, PlannedFor: plannedFor, Note: note, WinStart: winStart, WinEnd: winEnd})
	if err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

// planSpaceID risolve lo spazio indicato per riferimento (vuoto se non è indicato).
func planSpaceID(ctx context.Context, q *plansql.Queries, space string) (string, error) {
	var spaceID string
	if ref := strings.TrimSpace(space); ref != "" {
		var err error
		spaceID, err = q.SpaceByRef(ctx, ref)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.NotFound("space", "space", "spazio inesistente: %s", ref)
		}
		if err != nil {
			return "", err
		}
	}
	return spaceID, nil
}

// planServiceID risolve il servizio indicato per nome e, se l'applicazione non c'è, la ricava da lui.
func planServiceID(ctx context.Context, q *plansql.Queries, service, appID string) (string, string, error) {
	var svcID string
	if name := strings.TrimSpace(service); name != "" {
		svc, err := q.ServiceByName(ctx, name)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", appID, engine.InvalidParams("validation.devsecops.service_unknown", "service", map[string]any{"service": name}, "servizio sconosciuto: %s", name)
		}
		if err != nil {
			return "", appID, err
		}
		svcID = svc.ID
		svcApp := svc.ApplicationElementID
		switch {
		case svcApp != nil && appID != "" && *svcApp != appID:
			return "", appID, engine.InvalidParams("validation.devsecops.service_other_app", "service", map[string]any{"service": name}, "il servizio %s è associato a un'altra applicazione", name)
		case svcApp != nil && appID == "":
			appID = *svcApp
		}
	}
	return svcID, appID, nil
}

// CancelPlan annulla un rilascio pianificato non ancora agganciato, con il motivo.
func (s *Service) CancelPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) (*ReleaseDetail, error) {
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := plan.TargetReadable(ctx, tx, id); err != nil {
		return nil, err
	}
	q := plansql.New(tx)
	status, err := q.LockPlanStatus(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if status != "planned" {
		return nil, engine.InvalidCode("validation.devsecops.plan_not_open", "status", "il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato")
	}
	if err := plan.CancelPlan(ctx, tx, actor, id, core.Clip(reason, 1000)); err != nil {
		return nil, err
	}
	// Tolto dal rilascio di un asset: resta scritto che è fuori di proposito.
	if err := q.ExcludePlanFromAssetRelease(ctx, id); err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

// AddReleaseItem collega a mano un elemento al rilascio (della pipeline o pianificato).
func (s *Service) AddReleaseItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, target string, in plan.ItemInput) (*ReleaseDetail, error) {
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(target) {
		return nil, engine.ErrNotFound
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if len([]rune(reason)) > 1000 {
		return nil, engine.TooLong("reason", 1000, "il motivo è troppo lungo (al massimo 1000 caratteri)")
	}
	if strings.TrimSpace(in.Element) == "" {
		return nil, engine.Required("element", "scegli l'elemento da aggiungere")
	}
	el, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(in.Element))
	if errors.Is(err, engine.ErrNotFound) {
		return nil, engine.NotFound("element", "element", "elemento inesistente: %s", in.Element)
	}
	if err != nil {
		return nil, err
	}
	if el.Key == "" {
		return nil, engine.NotFound("element", "element", "elemento inesistente: %s", in.Element)
	}
	if err := plan.TargetReadable(ctx, tx, target); err != nil {
		return nil, err
	}
	q := plansql.New(tx)
	if err := q.LockPlan(ctx, target); err != nil {
		return nil, err
	}
	releaseID, planID, err := plan.ItemTarget(ctx, tx, target)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/items/"+releaseID+planID); err != nil {
		return nil, err
	}
	dup, err := q.ManualItemDuplicate(ctx, plansql.ManualItemDuplicateParams{ElementID: el.ID, ReleaseID: releaseID, PlanID: planID})
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.InvalidParams("validation.devsecops.item_already_linked", "element", map[string]any{"key": el.Key},
			"%s è già collegato a mano a questo rilascio", el.Key)
	}
	id := db.NewID()
	if err := q.InsertManualItem(ctx, plansql.InsertManualItemParams{ID: id, ReleaseID: sqlval.OptionalString(strings.TrimSpace(releaseID)),
		PlanID: sqlval.OptionalString(strings.TrimSpace(planID)), ElementID: el.ID, Reason: reason,
		AddedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID))}); err != nil {
		return nil, err
	}
	if err := plan.PlanOpsAudit(ctx, tx, actor, "devsecops.release_item.add", "release_item", id, plan.ReleaseItemAddedPayload{Release: releaseID, Plan: planID,
		Element: el.ID, Key: el.Key, Reason: reason}); err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, target)
}

// RemoveReleaseItem toglie un elemento collegato a mano, con il motivo. La riga resta, con chi
// l'ha tolto e perché.
func (s *Service) RemoveReleaseItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) (*ReleaseDetail, error) {
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if err := plan.ItemReadable(ctx, tx, id); err != nil {
		return nil, err
	}
	q := plansql.New(tx)
	if err := q.LockPlanOfItem(ctx, id); err != nil {
		return nil, err
	}
	removed, err := q.RemoveManualItem(ctx, plansql.RemoveManualItemParams{ID: id, RemovedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), Reason: sqlval.OptionalString(core.Clip(reason, 1000))})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rel, planID := removed.ReleaseID, removed.PlanID
	if err := plan.PlanOpsAudit(ctx, tx, actor, "devsecops.release_item.remove", "release_item", id, plan.ReleaseItemRemovedPayload{Release: sqlval.Deref(rel),
		Plan: sqlval.Deref(planID), Element: removed.ElementID, Reason: core.Clip(reason, 1000)}); err != nil {
		return nil, err
	}
	target := sqlval.Deref(rel)
	if target == "" {
		target = sqlval.Deref(planID)
	}
	return s.ReleaseDetailOf(ctx, tx, actor, target)
}
