package testmgmt

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// CaseRun è un'esecuzione nella storia di un caso.
type CaseRun struct {
	Variant     string     `json:"variant"`
	ID          string     `json:"id"`
	Origin      string     `json:"origin"`
	Status      string     `json:"status"`
	InProgress  bool       `json:"in_progress"`
	Cycle       string     `json:"cycle"`
	CycleID     *string    `json:"cycle_id"`
	Version     string     `json:"version"`
	Environment string     `json:"environment"`
	Tester      string     `json:"tester"`
	ExecutedAt  *time.Time `json:"executed_at"`
	CaseVersion *int       `json:"case_version"`
}

// CaseRuns è una pagina della storia delle esecuzioni di un caso, dalla più recente, con quante sono in tutto.
type CaseRuns struct {
	Items []CaseRun `json:"items"`
	Total int       `json:"total"`
}

const maxCaseRuns = 200

// CaseRuns legge la storia delle esecuzioni di un caso; senza limite, o con uno troppo alto, maxCaseRuns righe.
func (s *Service) CaseRuns(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, limit, offset int) (*CaseRuns, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.caseElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > maxCaseRuns {
		limit = maxCaseRuns
	}
	q := testsql.New(tx)
	total, err := q.CountCaseRuns(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListCaseRuns(ctx, testsql.ListCaseRunsParams{CaseID: el.ID, RowLimit: int64(limit), RowOffset: int64(max(offset, 0))})
	if err != nil {
		return nil, err
	}
	out := &CaseRuns{Items: make([]CaseRun, len(rows)), Total: int(total)}
	for i, r := range rows {
		out.Items[i] = CaseRun{Variant: r.Variant, ID: r.ID, Origin: r.Origin, Status: r.Status, InProgress: r.InProgress, Cycle: r.Cycle, CycleID: r.CycleID,
			Version: r.Version, Environment: r.Environment, Tester: r.Tester, ExecutedAt: r.ExecutedAt, CaseVersion: intp32(r.CaseVersion)}
	}
	return out, nil
}

// MyItem è un caso assegnato all'attore in un ciclo aperto.
type MyItem struct {
	CycleItem
	Cycle CycleRef `json:"cycle"`
}

// Mine elenca i casi da eseguire assegnati all'attore nei cicli aperti.
func (s *Service) Mine(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]MyItem, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	rows, err := testsql.New(tx).ListMyItems(ctx, sqlval.OptionalString(actor.MemberID))
	if err != nil {
		return nil, err
	}
	out := make([]MyItem, len(rows))
	for i, r := range rows {
		x := &out[i]
		x.ID, x.CaseID, x.CaseKey, x.CaseTitle, x.Status, x.OpenRunID = r.ID, r.CaseID, r.TestKey, r.TestName, r.Status, r.OpenRunID
		x.Cycle = CycleRef{ID: r.CycleID, Name: r.Name, Version: r.Release, Environment: r.Environment, ChangeNumber: r.ChangeNumber}
	}
	return out, nil
}

// LinkBug collega al passo un bug che c'è già (cercato per chiave), invece di aprirne uno nuovo. Come il bug nato dal
// passo, verifica il caso. Vale anche a esecuzione conclusa; l'esito non cambia.
func (s *Service) LinkBug(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, pos int, bugRef string) (*RunView, error) {
	v, err := s.bugRun(ctx, tx, actor, runID)
	if err != nil {
		return nil, err
	}
	if pos < 1 || pos > len(v.Steps) {
		return nil, engine.NotFound("step", "", "passo inesistente")
	}
	st := v.Steps[pos-1]
	if st.Bug != nil {
		return nil, engine.InvalidCode("validation.testing.step_has_bug", "step", "il passo ha già il bug %s", st.Bug.Key)
	}
	bug, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(bugRef))
	if err != nil {
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.NotFound("bug", "element", "bug inesistente")
		}
		return nil, err
	}
	if bug.TypeKey != "bug" {
		return nil, engine.InvalidCode("validation.testing.not_a_bug", "bug", "%s non è un bug", bug.Key)
	}
	if err := linkStepToBug(ctx, tx, actor, v, pos, bug.ID); err != nil {
		return nil, err
	}
	if err := trackStepBug(ctx, tx, actor, v, bug.ID); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.run.bug_link", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, stepBugPayload{Bug: bug.Key, Step: pos}); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, v.ID)
}

// UnlinkBug stacca dal passo il bug sbagliato (il bug resta com'è). Il collegamento «verifica» col caso si toglie solo
// se nessun altro passo di un'esecuzione di quel caso lo usa ancora.
func (s *Service) UnlinkBug(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, pos int) (*RunView, error) {
	v, err := s.bugRun(ctx, tx, actor, runID)
	if err != nil {
		return nil, err
	}
	if pos < 1 || pos > len(v.Steps) {
		return nil, engine.NotFound("step", "", "passo inesistente")
	}
	st := v.Steps[pos-1]
	if st.Bug == nil {
		return nil, engine.InvalidCode("validation.testing.step_no_bug", "step", "il passo non ha un bug collegato")
	}
	q := testsql.New(tx)
	if err := q.UnlinkStepBug(ctx, testsql.UnlinkStepBugParams{RunID: v.ID, Position: int32(pos)}); err != nil {
		return nil, err
	}
	if v.Case != nil {
		if err := q.UnlinkCaseFromBug(ctx, testsql.UnlinkCaseFromBugParams{Relation: RelVerifies, CaseID: v.Case.ID, BugID: st.Bug.ID}); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.run.bug_unlink", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, stepBugPayload{Bug: st.Bug.Key, Step: pos}); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, v.ID)
}

// intp32 converte un intero opzionale del database nel tipo della vista.
func intp32(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

// stepBugPayload è il dettaglio che il registro conserva quando un bug si collega a un passo o se ne stacca.
type stepBugPayload struct {
	Bug  string `json:"bug"`
	Step int    `json:"step"`
}

// linkStepToBug collega il bug al passo e, se il caso c'è, il caso al bug con la relazione «verifica».
// A esecuzione conclusa il bug si aggiunge e basta: l'esito del passo non cambia.
func linkStepToBug(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *RunView, pos int, bugID string) error {
	q := testsql.New(tx)
	if err := q.LinkStepBug(ctx, testsql.LinkStepBugParams{BugID: bugID, InProgress: v.InProgress, RunID: v.ID, Position: int32(pos)}); err != nil {
		return err
	}
	if v.Case == nil {
		return nil
	}
	return q.LinkCaseToTarget(ctx, testsql.LinkCaseToTargetParams{SourceID: v.Case.ID, TargetID: bugID, MemberID: sqlval.OptionalString(actor.MemberID), Relation: RelVerifies})
}
