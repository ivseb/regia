package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
	"strings"
)

// Target è un programma che partecipa al collaudo di un ciclo, con il firmatario (Signer). Se Mandatory la sua
// firma è obbligatoria; Cycle è il ciclo di prove su cui si pronuncia, e le firme sullo stesso ciclo sono o
// tutte obbligatorie o tutti pareri.
type Target struct {
	Program   string `json:"program"`
	Cycle     string `json:"cycle"`
	Signer    string `json:"signer"`
	Mandatory bool   `json:"mandatory"`
}

// AcceptancePlan è il piano di accettazione di un ciclo di collaudo: i programmi coinvolti (Targets, al
// massimo 100), i requisiti da verificare, chi dà l'accettazione finale (una persona, FinalMember, oppure un
// organo, FinalBody) i giorni concessi per chiudere le riserve (Days, 0-365) e l'anticipo in giorni
// dell'avviso di scadenza (WarningDays, 0-365; se nil, 7). Revision serve a rifiutare il salvataggio se il
// piano è cambiato; Reason è obbligatoria per chi amministra.
type AcceptancePlan struct {
	WarningDays  *int     `json:"warning_days"`
	Revision     int      `json:"revision"`
	Targets      []Target `json:"targets"`
	Requirements []string `json:"requirements"`
	FinalMember  string   `json:"final_member"`
	FinalBody    string   `json:"final_body"`
	Days         int      `json:"days"`
	Reason       string   `json:"reason"`
}

// warningDays traduce l'anticipo facoltativo del piano nel parametro nullo della query.
func warningDays(d *int) *int32 {
	if d == nil {
		return nil
	}
	return new(int32(*d))
}

func planError(ctx context.Context) error {
	return engine.InvalidCode("validation.programs.conditions", "plan", "%s", i18n.Tc(ctx, "programs.conditions"))
}
func (p AcceptancePlan) valid(id string) bool {
	if p.WarningDays != nil && (*p.WarningDays < 0 || *p.WarningDays > 365) {
		return false
	}
	if !engine.IsUUID(id) || p.Days < 0 || p.Days > 365 || len(p.Targets) > 100 || len(p.Requirements) > 500 {
		return false
	}
	if p.FinalMember != "" && (!engine.IsUUID(p.FinalMember) || p.FinalBody != "") {
		return false
	}
	if p.FinalBody != "" && !engine.IsUUID(p.FinalBody) {
		return false
	}
	return p.validTargets(id)
}
func (p AcceptancePlan) validTargets(id string) bool {
	seen := map[string]bool{}
	cycles := map[string]bool{}
	anchor := false
	for _, t := range p.Targets {
		if seen[t.Program] || !engine.IsUUID(t.Program) || !engine.IsUUID(t.Signer) || t.Cycle != "" && !engine.IsUUID(t.Cycle) {
			return false
		}
		if t.Mandatory && t.Signer == p.FinalMember {
			return false
		}
		// Un parere sullo stesso ciclo di una firma obbligatoria ne erediterebbe l’esito.
		if t.Cycle != "" {
			if required, ok := cycles[t.Cycle]; ok && required != t.Mandatory {
				return false
			}
			cycles[t.Cycle] = t.Mandatory
		}
		seen[t.Program] = true
		anchor = anchor || t.Mandatory && t.Cycle == id
	}
	return anchor
}

// reasonPayload è il corpo del registro per le modifiche al piano di accettazione.
type reasonPayload struct {
	Reason string `json:"reason"`
}

func planAudit(ctx context.Context, tx pgx.Tx, a engine.Actor, id, action, reason string) error {
	if reason == "" {
		reason = engine.ByAdminReasonOf(ctx)
	}
	if engine.ActsAsAdmin(a) && strings.TrimSpace(reason) == "" {
		return engine.ErrByAdminReason("")
	}
	return audit.AppendPayload(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Action: action, EntityType: "test_cycle", EntityID: id},
		reasonPayload{Reason: reason})
}

// SavePlan salva il piano di accettazione del ciclo di collaudo. Serve scrivere i test (o amministrare
// l'organizzazione); il piano deve avere almeno una firma obbligatoria sul ciclo stesso e il firmatario finale
// non può firmare come obbligatorio. Scrive l'audit con il motivo.
func (s *Service) SavePlan(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, p AcceptancePlan) error {
	if !a.Has(PermWrite) && !engine.ActsAsAdmin(a) {
		return engine.ErrForbidden
	}
	if !p.valid(id) {
		return planError(ctx)
	}
	if err := planAudit(ctx, tx, a, id, "testing.acceptance.plan", p.Reason); err != nil {
		return err
	}
	q := testsql.New(tx)
	project, err := q.LockAcceptanceCycle(ctx, id)
	if err != nil {
		return planError(ctx)
	}
	if _, err = s.eng.Get(ctx, tx, a, project); err != nil {
		return err
	}
	if handled, err := fillMissingCycles(ctx, tx, id, p); err != nil || handled {
		return err
	}
	rev, err := sqlval.Int32(p.Revision)
	if err != nil {
		return planError(ctx)
	}
	n, err := q.UpsertAcceptancePlan(ctx, testsql.UpsertAcceptancePlanParams{AnchorID: id, FinalMember: sqlval.OptionalString(p.FinalMember),
		FinalBody: sqlval.OptionalString(p.FinalBody), Days: int32(p.Days), Revision: rev, WarningDays: warningDays(p.WarningDays)})
	if err != nil {
		return planError(ctx)
	}
	if n != 1 {
		return engine.ErrConflict
	}
	if err = q.DeleteAcceptanceTargets(ctx, id); err != nil {
		return err
	}
	for _, t := range p.Targets {
		if err = assignTarget(ctx, tx, id, t); err != nil {
			return err
		}
	}
	if err = q.DeleteAcceptanceRequirements(ctx, id); err != nil {
		return err
	}
	for _, ref := range p.Requirements {
		el, err := s.eng.Get(ctx, tx, a, strings.TrimSpace(ref))
		if err != nil || el.TypeKey != "requirement" {
			return planError(ctx)
		}
		if err = q.AddAcceptanceRequirement(ctx, testsql.AddAcceptanceRequirementParams{AnchorID: id, RequirementID: el.ID}); err != nil {
			return err
		}
	}
	return nil
}

func assignTarget(ctx context.Context, tx pgx.Tx, id string, t Target) error {
	n, err := testsql.New(tx).AssignAcceptanceTarget(ctx, testsql.AssignAcceptanceTargetParams{AnchorID: id, ProgramID: t.Program,
		CycleID: sqlval.OptionalString(t.Cycle), SignerID: t.Signer, Mandatory: t.Mandatory})
	if err != nil || n != 1 {
		return planError(ctx)
	}
	return nil
}

// AcceptancePlan dà in JSON il piano di accettazione del ciclo, composto dal database. Serve scrivere i test
// (o amministrare) e poter leggere il progetto del ciclo; ErrNotFound se il ciclo non ha un progetto.
func (s *Service) AcceptancePlan(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (json.RawMessage, error) {
	if !a.Has(PermWrite) && !engine.ActsAsAdmin(a) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if v.Project == nil {
		return nil, engine.ErrNotFound
	}
	if _, err = s.eng.Get(ctx, tx, a, v.Project.ID); err != nil {
		return nil, err
	}
	raw, err := testsql.New(tx).AcceptancePlanDocument(ctx, id)
	return json.RawMessage(raw), err
}

// Se più direzioni condividono il ciclo, il motore esige la decisione di
// ciascun titolare. L'eventuale firma finale segue le decisioni dei singoli cicli.
func (s *Service) openAcceptance(ctx context.Context, tx pgx.Tx, a engine.Actor, project *engine.Element, id, label string) (string, error) {
	shape, err := testsql.New(tx).AcceptanceApprovalShape(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.ap.OpenSubjectWith(ctx, tx, a, project, SubjectAcceptance, StageAcceptance, label, approval.Facts{})
	}
	if err != nil {
		return "", err
	}
	if shape.Blocked || len(shape.Signers) == 0 {
		return "", planError(ctx)
	}
	var steps []approval.Step
	for _, m := range shape.Signers {
		steps = append(steps, approval.Step{Approvers: []approval.Approver{{Member: m}}})
	}
	if shape.AnchorID == id && (shape.FinalMember != "" || shape.FinalBody != "") {
		steps = append(steps, approval.Step{Approvers: []approval.Approver{{Member: shape.FinalMember, Body: shape.FinalBody}}})
	}
	return s.ap.OpenSubjectRule(ctx, tx, a, project, SubjectAcceptance, label, 0, approval.Rule{Steps: steps})
}

// Dopo la prima richiesta si possono solo associare i cicli ancora mancanti.
// Le decisioni già prese non si trasferiscono a un nuovo perimetro.
func fillMissingCycles(ctx context.Context, tx pgx.Tx, id string, p AcceptancePlan) (bool, error) {
	q := testsql.New(tx)
	locked, err := q.PlanHasLockedCycles(ctx, id)
	if err != nil || !locked {
		return false, err
	}
	rev, err := sqlval.Int32(p.Revision)
	if err != nil {
		return false, err
	}
	n, err := q.BumpPlanRevision(ctx, testsql.BumpPlanRevisionParams{AnchorID: id, Revision: rev, FinalMember: sqlval.OptionalString(p.FinalMember),
		FinalBody: sqlval.OptionalString(p.FinalBody), Days: int32(p.Days), WarningDays: warningDays(p.WarningDays), TargetCount: int64(len(p.Targets)), Requirements: p.Requirements})
	if err != nil {
		return false, err
	}
	if n != 1 {
		return false, engine.ErrConflict
	}
	added := false
	for _, t := range p.Targets {
		cycle, err := q.TargetCycle(ctx, testsql.TargetCycleParams{AnchorID: id, ProgramID: t.Program, SignerID: t.Signer, Mandatory: t.Mandatory})
		if err != nil || cycle != "" && cycle != t.Cycle {
			return false, engine.ErrConflict
		}
		if cycle == t.Cycle {
			continue
		}
		if err = q.DeleteProgramTarget(ctx, testsql.DeleteProgramTargetParams{AnchorID: id, ProgramID: t.Program}); err != nil {
			return false, err
		}
		if err = assignTarget(ctx, tx, id, t); err != nil {
			return false, err
		}
		added = true
	}
	if !added {
		return false, engine.ErrConflict
	}
	return true, nil
}
