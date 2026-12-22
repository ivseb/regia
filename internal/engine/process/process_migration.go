package process

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
)

// MigrationGroup è un gruppo di elementi da migrare: stessa versione di partenza, stessa fase.
type MigrationGroup struct {
	FromVersion int    `json:"from_version"`
	Phase       string `json:"phase"`
	Count       int    `json:"count"`
	TargetPhase string `json:"target_phase"` // vuoto = nessuna fase corrispondente nella versione di arrivo
	OK          bool   `json:"ok"`
}

// MigrationPlan è l'anteprima di una migrazione.
type MigrationPlan struct {
	ToVersion int              `json:"to_version"`
	Groups    []MigrationGroup `json:"groups"`
	Total     int              `json:"total"`
	Blocked   int              `json:"blocked"`
}

// MigrationInput: versione di arrivo (0 = corrente), versioni di partenza (vuoto = tutte le altre),
// corrispondenza tra fasi per quelle rinominate o tolte.
type MigrationInput struct {
	ToVersion    int               `json:"to_version"`
	FromVersions []int             `json:"from_versions"`
	PhaseMap     map[string]string `json:"phase_map"`
}

func (s *Service) migrationPlan(ctx context.Context, tx pgx.Tx, processID string, in MigrationInput) (*MigrationPlan, string, *core.Workflow, error) {
	q := processsql.New(tx)
	var to processsql.PublishedVersionOfProcessRow
	var err error
	if in.ToVersion != 0 {
		var byNumber processsql.ProcessVersionByNumberNotDraftRow
		byNumber, err = versionNotDraftByNumber(ctx, q, processID, in.ToVersion)
		to = processsql.PublishedVersionOfProcessRow(byNumber)
	} else {
		to, err = q.PublishedVersionOfProcess(ctx, processID)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", nil, core.NotFound("to_version", "", "versione di arrivo inesistente o non pubblicata")
		}
		return nil, "", nil, err
	}
	toID, toNum := to.ID, int(to.Number)
	target, err := core.LoadVersion(ctx, tx, toID)
	if err != nil {
		return nil, "", nil, err
	}
	from, err := int32List(in.FromVersions)
	if err != nil {
		return nil, "", nil, err
	}
	rows, err := q.MigrationGroups(ctx, processsql.MigrationGroupsParams{ProcessID: processID, ToID: toID, FromVersions: from})
	if err != nil {
		return nil, "", nil, err
	}
	plan := &MigrationPlan{ToVersion: toNum, Groups: []MigrationGroup{}}
	for _, r := range rows {
		mg := MigrationGroup{FromVersion: int(r.Number), Phase: r.Phase, Count: int(r.Total)}
		name := mg.Phase
		if m, ok := in.PhaseMap[name]; ok && m != "" {
			name = m
		}
		for _, p := range target.Phases {
			if strings.EqualFold(p.Name, name) {
				mg.TargetPhase, mg.OK = p.Name, true
			}
		}
		plan.Total += mg.Count
		if !mg.OK {
			plan.Blocked += mg.Count
		}
		plan.Groups = append(plan.Groups, mg)
	}
	return plan, toID, target, nil
}

// PreviewMigration mostra cosa succederebbe migrando gli elementi alla versione di arrivo.
func (s *Service) PreviewMigration(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, in MigrationInput) (*MigrationPlan, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	plan, _, _, err := s.migrationPlan(ctx, tx, id, in)
	return plan, err
}

// Migrate sposta gli elementi sulla versione di arrivo. Si rifiuta se qualche fase non ha
// corrispondenza: chi configura deve indicarla in PhaseMap. Ogni elemento migrato ha
// una voce nella storia; l'audit registra la migrazione con i numeri.
func (s *Service) Migrate(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, in MigrationInput) (*MigrationPlan, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, typeID, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	plan, toID, target, err := s.migrationPlan(ctx, tx, id, in)
	if err != nil {
		return nil, err
	}
	if plan.Blocked > 0 {
		return plan, core.Invalid("phase_map", "%d elementi sono in fasi che la versione %d non ha: indica dove portarli", plan.Blocked, plan.ToVersion)
	}
	if err := s.moveGroups(ctx, tx, actor, id, typeID, toID, plan.ToVersion, target, plan.Groups); err != nil {
		return nil, err
	}
	if err := AuditProcess(ctx, tx, actor, "process.migrate", id, map[string]any{
		"to_version": plan.ToVersion, "total": plan.Total, "groups": plan.Groups, "phase_map": in.PhaseMap}); err != nil {
		return nil, err
	}
	return plan, nil
}

// moveGroups sposta gli elementi dei gruppi sulla versione di arrivo (nella fase corrispondente),
// con una voce nella storia di ciascuno. È la macchina di migrazione, usata dalla migrazione
// esplicita e dalla regola di transizione all'entrata in vigore.
func (s *Service) moveGroups(ctx context.Context, tx pgx.Tx, actor core.Actor, processID, typeID, toID string, toNumber int, target *core.Workflow, groups []MigrationGroup) error {
	t, err := core.LoadTypeByID(ctx, tx, typeID)
	if err != nil {
		return err
	}
	states := core.PhaseStates(target, t.Options)
	for _, g := range groups {
		st, ok := core.FindState(states, g.TargetPhase)
		if !ok {
			return fmt.Errorf("fase %q senza opzione di stato", g.TargetPhase)
		}
		q := processsql.New(tx)
		fromID, err := q.ProcessVersionIDByNumber(ctx, processsql.ProcessVersionIDByNumberParams{ProcessID: processID, Number: int32(g.FromVersion)})
		if err != nil {
			return err
		}
		// Storia per ogni elemento, poi lo spostamento, in due istruzioni sullo stesso insieme.
		if err := q.RecordMigrationActivity(ctx, processsql.RecordMigrationActivityParams{ActorID: sqlval.OptionalString(actor.MemberID),
			ToVersion: int32(toNumber), ToState: st.Name, FromVersion: int32(g.FromVersion), FromPhase: g.Phase, FromID: fromID}); err != nil {
			return err
		}
		if err := q.MoveElementsToVersion(ctx, processsql.MoveElementsToVersionParams{ToID: toID, StateID: st.ID,
			FromID: fromID, FromPhase: g.Phase}); err != nil {
			return err
		}
	}
	return nil
}
