package plan

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/platform/sqlval"
)

func workPackageMode(ctx context.Context, tx pgx.Tx, in ItemInput) (string, error) {
	mode := core.ModeAgile
	if in.Mode != nil {
		mode = *in.Mode
	}
	if !slices.Contains(core.Modes, mode) {
		return "", engine.InvalidCode("validation.projects.mode", "delivery_mode", "modo di consegna non ammesso (agile, waterfall, supplier)")
	}

	if err := validTeam(ctx, tx, in.TeamID); err != nil {
		return "", err
	}
	if err := validElement(ctx, tx, in.ApplicationID, "application", "application_id", "applicazione"); err != nil {
		return "", err
	}
	if err := validElement(ctx, tx, in.SupplierID, "ict_provider", "supplier_id", "fornitore"); err != nil {
		return "", err
	}
	return mode, nil
}

func insertItemDetails(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, projectID, wpID, wpPhase string, in ItemInput) error {
	q := itemssql.New(tx)
	switch in.Kind {
	case core.TypeWorkPackage:
		err := q.AddWorkPackage(ctx, itemssql.AddWorkPackageParams{
			ElementID: elementID, ProjectID: projectID, PhaseID: sqlval.OptionalString(in.PhaseID), DeliveryMode: *in.Mode,
			ApplicationID: sqlval.OptionalString(sqlval.Deref(in.ApplicationID)), TeamID: sqlval.OptionalString(sqlval.Deref(in.TeamID)),
			SupplierID: sqlval.OptionalString(sqlval.Deref(in.SupplierID)), EstimateEffortDays: in.EffortDays, Weight: in.Weight,
			ImpactID: sqlval.OptionalString(in.impactID), RestartImpactID: sqlval.OptionalString(in.restartImpactID),
		})
		if err != nil {
			return err
		}
		return setTeamLead(ctx, tx, actor, elementID, sqlval.Deref(in.TeamID))
	case core.TypeActivity:
		return q.AddActivity(ctx, itemssql.AddActivityParams{ElementID: elementID, ProjectID: projectID, WorkPackageID: wpID, EstimateEffortDays: in.EffortDays})
	case core.TypeMilestone:
		phase := in.PhaseID
		if phase == "" {
			phase = wpPhase
		}
		return q.AddMilestone(ctx, itemssql.AddMilestoneParams{
			ElementID: elementID, ProjectID: &projectID, PhaseID: sqlval.OptionalString(phase),
			WorkPackageID: sqlval.OptionalString(wpID), Contractual: in.Contractual != nil && *in.Contractual,
		})
	}
	return nil
}

func authorizeItemPatch(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, el *engine.Element, in ItemPatch) error {
	if ok, err := canPlanItem(ctx, tx, actor, projectID, el); err != nil || !ok {
		// Il responsabile della voce corregge solo la stima.
		if ok2, err2 := core.CanUpdateItem(ctx, tx, actor, projectID, el); err2 != nil || !ok2 || in.Title != nil || in.PhaseID != nil || in.Mode != nil ||
			in.TeamID != nil || in.ApplicationID != nil || in.SupplierID != nil || in.AssigneeID != nil || in.Weight != nil {
			return core.FirstErr(core.FirstErr(err, err2), engine.ErrForbidden)
		}
	}
	return nil
}

func checkItemPatch(ctx context.Context, tx pgx.Tx, projectID string, el *engine.Element, in ItemPatch) error {
	if in.EffortDays != nil && *in.EffortDays < 0 {
		return engine.InvalidCode("validation.not_negative", "estimate_effort_days", "non può essere negativa")
	}

	for _, name := range in.Clear {
		if name != "estimate_effort_days" || in.EffortDays != nil {
			return engine.InvalidValue("clear", "si svuota solo la stima (estimate_effort_days), e non insieme a un valore nuovo")
		}

	}
	if len(in.Clear) > 0 && el.TypeKey == core.TypeMilestone {
		return engine.InvalidValue("clear", "una milestone non ha una stima")
	}
	if in.Weight != nil && *in.Weight < 0 {
		return engine.InvalidCode("validation.projects.weight", "weight", "il peso deve essere maggiore di zero")
	}
	if in.Mode != nil && !slices.Contains(core.Modes, *in.Mode) {
		return engine.InvalidCode("validation.projects.mode", "delivery_mode", "modo di consegna non ammesso (agile, waterfall, supplier)")
	}
	return checkItemReferences(ctx, tx, projectID, el, in)
}

func checkItemReferences(ctx context.Context, tx pgx.Tx, projectID string, el *engine.Element, in ItemPatch) error {
	if in.Mode != nil && el.TypeKey == core.TypeWorkPackage {
		if err := modeChangeAllowed(ctx, tx, el.ID, *in.Mode); err != nil {
			return err
		}
	}
	if in.PhaseID != nil {
		if err := validPhase(ctx, tx, projectID, *in.PhaseID); err != nil {
			return err
		}
	}
	if err := validTeam(ctx, tx, in.TeamID); err != nil {
		return err
	}
	if err := validElement(ctx, tx, in.ApplicationID, "application", "application_id", "applicazione"); err != nil {
		return err
	}
	if err := validElement(ctx, tx, in.SupplierID, "ict_provider", "supplier_id", "fornitore"); err != nil {
		return err
	}
	return nil
}

func changeItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in ItemPatch) error {
	q := itemssql.New(tx)
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
		}
		if len(t) > 500 {
			return engine.TooLong("title", 500, "titolo troppo lungo (massimo 500 caratteri)")
		}
		if err := q.RenameItem(ctx, itemssql.RenameItemParams{ID: el.ID, Title: t}); err != nil {
			return err
		}
	}
	if in.AssigneeID != nil {
		if err := q.AssignItem(ctx, itemssql.AssignItemParams{ID: el.ID, AssigneeID: sqlval.OptionalString(*in.AssigneeID)}); err != nil {
			if strings.Contains(err.Error(), "foreign key") || strings.Contains(err.Error(), "uuid") {
				return engine.InvalidCode("validation.member_not_found", "assignee_id", "persona inesistente")
			}
			return err
		}
	}
	switch el.TypeKey {
	case core.TypeWorkPackage:
		if err := q.EditWorkPackage(ctx, in.workPackageParams(el.ID)); err != nil {
			return err
		}
		if in.TeamID != nil {
			return setTeamLead(ctx, tx, actor, el.ID, *in.TeamID)
		}
	case core.TypeActivity:
		return q.EditActivity(ctx, itemssql.EditActivityParams{ElementID: el.ID, EstimateEffortDays: in.EffortDays, ClearEffort: len(in.Clear) > 0})
	case core.TypeMilestone:
		return q.EditMilestone(ctx, itemssql.EditMilestoneParams{ElementID: el.ID, SetPhase: in.PhaseID != nil, PhaseID: sqlval.OptionalString(sqlval.Deref(in.PhaseID)), Contractual: in.Contractual})
	}
	return nil
}

func (in ItemPatch) workPackageParams(id string) itemssql.EditWorkPackageParams {
	weight := in.Weight
	if weight != nil && *weight == 0 {
		weight = nil
	}
	return itemssql.EditWorkPackageParams{
		ElementID: id, DeliveryMode: in.Mode,
		SetPhase: in.PhaseID != nil, PhaseID: sqlval.OptionalString(sqlval.Deref(in.PhaseID)),
		SetTeam: in.TeamID != nil, TeamID: sqlval.OptionalString(sqlval.Deref(in.TeamID)),
		SetApplication: in.ApplicationID != nil, ApplicationID: sqlval.OptionalString(sqlval.Deref(in.ApplicationID)),
		SetSupplier: in.SupplierID != nil, SupplierID: sqlval.OptionalString(sqlval.Deref(in.SupplierID)),
		SetWeight: in.Weight != nil, Weight: weight, EstimateEffortDays: in.EffortDays, ClearEffort: len(in.Clear) > 0,
	}
}
