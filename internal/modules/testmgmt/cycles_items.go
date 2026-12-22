package testmgmt

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
)

// AddItemsResult dice quanti casi sono entrati nel ciclo e quanti si sono saltati.
type AddItemsResult struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
}

// PlanInput aggiunge casi al ciclo: per chiave, o tutti quelli di una cartella.
type PlanInput struct {
	FromCycle string   `json:"from_cycle"`
	Variants  []string `json:"variants"`
	Cases     []string `json:"cases"`
	Folder    string   `json:"folder"`
	Deep      bool     `json:"deep"`
	Assignee  string   `json:"assignee"`
}

// planCaseIDs raccoglie i casi da pianificare: quelli indicati e quelli della cartella che l'attore può leggere.
func (s *Service) planCaseIDs(ctx context.Context, tx pgx.Tx, actor engine.Actor, in PlanInput) ([]string, error) {
	q := testsql.New(tx)
	ids := []string{}
	for _, ref := range in.Cases {
		c, err := s.caseElement(ctx, tx, actor, ref)
		if err != nil {
			return nil, err
		}
		if c.StateCategory == "cancelled" {
			return nil, engine.InvalidCode("validation.testing.case_obsolete", "cases", "il caso %s è obsoleto", c.Key)
		}
		ids = append(ids, c.ID)
	}
	if in.Folder != "" {
		more, err := q.FolderCaseIDs(ctx, testsql.FolderCaseIDsParams{Folder: &in.Folder, Deep: &in.Deep})
		if err != nil {
			return nil, err
		}
		for _, id := range more {
			if ok, err := s.eng.CanRead(ctx, tx, actor, id); err != nil {
				return nil, err
			} else if ok {
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

// planSelection dice quali casi e varianti entrano nel ciclo: quelli di un altro ciclo, oppure i casi scelti per ogni variante.
func (s *Service) planSelection(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string, in PlanInput, ids, variants []string) (cases, configs []string, err error) {
	if in.FromCycle != "" {
		if len(in.Cases) > 0 || in.Folder != "" || len(in.Variants) > 0 || in.FromCycle == cycleID {
			return nil, nil, engine.InvalidCode("validation.testing.copy_plan", "from_cycle", "Scegli un ciclo di origine diverso, senza altri casi o varianti.")
		}
		source, err := s.Cycle(ctx, tx, actor, in.FromCycle)
		if err != nil {
			return nil, nil, err
		}
		for _, it := range source.Items {
			if it.CaseID != nil {
				cases = append(cases, *it.CaseID)
				configs = append(configs, it.Variant)
			}
		}
	} else {
		for _, id := range ids {
			for _, variant := range variants {
				cases = append(cases, id)
				configs = append(configs, variant)
			}
		}
	}
	return cases, configs, nil
}

// AddItems pianifica casi nel ciclo; quelli già presenti si saltano.
func (s *Service) AddItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string, in PlanInput) (*AddItemsResult, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, cycleID)
	if err != nil {
		return nil, err
	}
	if v.Origin != "native" {
		return nil, engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	q := testsql.New(tx)
	ids, err := s.planCaseIDs(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	var assignee *string
	if in.Assignee != "" {
		if err := checkMember(ctx, tx, in.Assignee); err != nil {
			return nil, err
		}
		assignee = &in.Assignee
	}
	variants, err := normalizeVariants(in.Variants)
	if err != nil {
		return nil, err
	}
	if len(ids)*len(variants) > maxItems {
		return nil, engine.InvalidCode("validation.testing.too_many_items", "cases", "al massimo 2000 casi per ciclo")
	}
	cases, configs, err := s.planSelection(ctx, tx, actor, v.ID, in, ids, variants)
	if err != nil {
		return nil, err
	}
	// Copiamo solo riferimenti a casi visibili e non obsoleti. I tentativi,
	// le decisioni e la firma restano nel ciclo da cui si è partiti.
	if err := q.LockCycleRow(ctx, v.ID); err != nil {
		return nil, err
	}
	n, err := q.PlanCycleItems(ctx, testsql.PlanCycleItemsParams{CycleID: v.ID, Cases: cases, AssigneeID: assignee, Variants: configs})
	if err != nil {
		return nil, err
	}
	added := int(n)
	total, err := q.CountCycleItems(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	if total > maxItems {
		return nil, engine.InvalidCode("validation.testing.too_many_items", "cases", "al massimo 2000 casi per ciclo")
	}
	if added > 0 {
		if err := s.decayAcceptance(ctx, tx, actor, v.ID, ""); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.cycle.plan", EntityType: "test_cycle", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Added     int    `json:"added"`
		FromCycle string `json:"from_cycle"`
	}{added, in.FromCycle}); err != nil {
		return nil, err
	}
	return &AddItemsResult{Added: added, Skipped: len(cases) - added}, nil
}

func checkMember(ctx context.Context, tx pgx.Tx, id string) error {
	ok, err := testsql.New(tx).MemberExists(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.testing.member", "assignee", "persona inesistente")
	}
	return nil
}

// itemOf legge un caso pianificato con il suo ciclo.
func (s *Service) itemOf(ctx context.Context, tx pgx.Tx, itemID string) (cycleID, origin, status string, err error) {
	row, err := testsql.New(tx).ItemCycleInfo(ctx, itemID)
	cycleID, origin, status = row.ID, row.Origin, row.Status
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.NotFound("item", "", "caso pianificato inesistente")
	}
	return
}

// AssignItem cambia chi esegue un caso pianificato ("" = nessuno).
func (s *Service) AssignItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemID, member string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	_, origin, _, err := s.itemOf(ctx, tx, itemID)
	if err != nil {
		return err
	}
	if origin != "native" {
		return engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	var m *string
	if member != "" {
		if err := checkMember(ctx, tx, member); err != nil {
			return err
		}
		m = &member
	}
	return testsql.New(tx).AssignItem(ctx, testsql.AssignItemParams{ID: itemID, AssigneeID: m})
}

// RemoveItem toglie un caso dal ciclo, se non ha esecuzioni.
func (s *Service) RemoveItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemID string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	cycleID, origin, _, err := s.itemOf(ctx, tx, itemID)
	if err != nil {
		return err
	}
	if origin != "native" {
		return engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	q := testsql.New(tx)
	runs, err := q.ItemHasRuns(ctx, itemID)
	if err != nil {
		return err
	}
	if runs {
		return engine.InvalidCode("validation.testing.item_has_runs", "item", "il caso ha già esecuzioni nel ciclo: segnalo come non applicabile invece di toglierlo")
	}
	if err := q.DeleteItem(ctx, itemID); err != nil {
		return err
	}
	if err := s.decayAcceptance(ctx, tx, actor, cycleID, ""); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "testing.cycle.unplan", EntityType: "test_cycle", EntityID: cycleID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}
