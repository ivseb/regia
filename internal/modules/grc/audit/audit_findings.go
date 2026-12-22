package audit

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/evidence"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Rilievi

// Finding è un rilievo dell'auditor su un controllo.
type Finding struct {
	ID          string     `json:"id"`
	Engagement  string     `json:"engagement"`
	Control     Brief      `json:"control"`
	Severity    string     `json:"severity"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"` // open | plan_proposed | closed
	ActionPlan  string     `json:"action_plan"`
	ActionDue   string     `json:"action_due"`
	PlanBy      string     `json:"plan_by"`
	PlanAt      *time.Time `json:"plan_at"`
	ClosureNote string     `json:"closure_note"`
	OpenedBy    string     `json:"opened_by"`
	OpenedAt    time.Time  `json:"opened_at"`
	ClosedBy    string     `json:"closed_by"`
	ClosedAt    *time.Time `json:"closed_at"`
	CanPlan     bool       `json:"can_plan"`
	CanClose    bool       `json:"can_close"`
}

// FindingInput apre un rilievo.
type FindingInput struct {
	Control     string `json:"control"`
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// findingFilter sceglie i rilievi da leggere: i campi vuoti non filtrano.
type findingFilter struct{ id, engagement, control string }

func (s *Service) findings(ctx context.Context, tx pgx.Tx, actor engine.Actor, flt findingFilter) ([]Finding, error) {
	rows, err := grcsql.New(tx).ListFindings(ctx, grcsql.ListFindingsParams{ID: sqlval.OptionalString(flt.id),
		EngagementID: sqlval.OptionalString(flt.engagement), ControlID: sqlval.OptionalString(flt.control)})
	if err != nil {
		return nil, err
	}
	out := make([]Finding, 0, len(rows))
	for _, r := range rows {
		f := Finding{ID: r.ID, Engagement: r.EngagementID, Control: Brief{ID: r.ControlID, Key: sqlval.Deref(r.ControlKey), Title: r.ControlTitle},
			Severity: r.Severity, Title: r.Title, Description: r.Description, Status: r.Status, ActionPlan: r.ActionPlan, PlanBy: r.PlanBy,
			PlanAt: r.PlanAt, ClosureNote: r.ClosureNote, OpenedBy: r.OpenedBy, OpenedAt: r.OpenedAt, ClosedBy: r.ClosedBy, ClosedAt: r.ClosedAt}
		if r.ActionDue != nil {
			f.ActionDue = r.ActionDue.Format(time.DateOnly)
		}
		f.CanPlan = f.Status != "closed" && canRespond(actor, r.Owner)
		f.CanClose = f.Status != "closed" && actor.Has(PermAudit)
		out = append(out, f)
	}
	return out, nil
}

func (s *Service) oneFinding(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Finding, error) {
	if !core.UuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	l, err := s.findings(ctx, tx, actor, findingFilter{id: id})
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, engine.ErrNotFound
	}
	return &l[0], nil
}

// OpenFinding apre un rilievo su un controllo del perimetro.
func (s *Service) OpenFinding(ctx context.Context, tx pgx.Tx, actor engine.Actor, engID string, in FindingInput) (*Finding, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	e, err := s.requireEngagement(ctx, tx, engID, true)
	if err != nil {
		return nil, err
	}
	switch in.Severity {
	case "low", "medium", "high", "critical":
	default:
		return nil, engine.InvalidCode("validation.audit.severity_invalid", "severity", "gravità non ammessa (low, medium, high, critical)")
	}
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	if in.Title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if len(in.Title) > 200 || len(in.Description) > 10000 {
		return nil, engine.InvalidCode("validation.too_long", "title", "testo troppo lungo")
	}
	cid, err := s.inScope(ctx, tx, e, in.Control)
	if err != nil {
		return nil, err
	}
	_, _, owner, err := controlInfo(ctx, tx, cid)
	if err != nil {
		return nil, err
	}
	id, err := grcsql.New(tx).InsertFinding(ctx, grcsql.InsertFindingParams{EngagementID: engID, ControlID: cid, Severity: in.Severity, Title: in.Title,
		Description: in.Description, OpenedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.finding.open", "grc_audit_finding", id, map[string]any{"engagement": engID, "control": in.Control, "severity": in.Severity, "title": in.Title}); err != nil {
		return nil, err
	}
	if err := s.notifyAudit(ctx, tx, actor, cid, []string{owner}, AuditNotice{Event: "finding_opened", Title: in.Title, Severity: in.Severity, Finding: id}); err != nil {
		return nil, err
	}
	return s.oneFinding(ctx, tx, actor, id)
}

// PlanInput è il piano d'azione del responsabile.
type PlanInput struct {
	Plan string `json:"action_plan"`
	Due  string `json:"action_due"`
}

// ProposePlan registra il piano d'azione del rilievo (responsabile del controllo o compliance).
func (s *Service) ProposePlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in PlanInput) (*Finding, error) {
	f, err := s.oneFinding(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if !f.CanPlan {
		if f.Status == "closed" {
			return nil, engine.InvalidCode("validation.audit.finding_closed", "finding", "il rilievo è già chiuso")
		}
		return nil, engine.ErrForbidden
	}
	in.Plan = strings.TrimSpace(in.Plan)
	if in.Plan == "" {
		return nil, engine.InvalidCode("validation.audit.plan_required", "action_plan", "scrivi il piano d'azione")
	}
	if len(in.Plan) > 10000 {
		return nil, engine.InvalidCode("validation.note_too_long", "action_plan", "piano troppo lungo")
	}
	due, err := evidence.ParseDay("action_due", in.Due)
	if err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	if err := q.ProposeFindingPlan(ctx, grcsql.ProposeFindingPlanParams{ID: id, ActionPlan: in.Plan, ActionDue: due, PlanBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.finding.plan", "grc_audit_finding", id, map[string]any{"control": f.Control.Key, "due": in.Due}); err != nil {
		return nil, err
	}
	opener, _ := q.FindingOpener(ctx, id)
	if err := s.notifyAudit(ctx, tx, actor, f.Control.ID, []string{opener}, AuditNotice{Event: "finding_plan", Title: f.Title, Finding: id}); err != nil {
		return nil, err
	}
	return s.oneFinding(ctx, tx, actor, id)
}

// CloseFinding chiude il rilievo (solo l'auditor), con una nota.
func (s *Service) CloseFinding(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, note string) (*Finding, error) {
	if err := requireAudit(actor); err != nil {
		return nil, err
	}
	f, err := s.oneFinding(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if f.Status == "closed" {
		return nil, engine.InvalidCode("validation.audit.finding_closed", "finding", "il rilievo è già chiuso")
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, engine.InvalidCode("validation.audit.note_required", "note", "scrivi perché chiudi il rilievo")
	}
	if len(note) > 10000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	q := grcsql.New(tx)
	if err := q.CloseFindingRow(ctx, grcsql.CloseFindingRowParams{ID: id, ClosureNote: note, ClosedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.audit.finding.close", "grc_audit_finding", id, map[string]any{"control": f.Control.Key}); err != nil {
		return nil, err
	}
	_, _, owner, err := controlInfo(ctx, tx, f.Control.ID)
	if err != nil {
		return nil, err
	}
	planner, _ := q.FindingPlanner(ctx, id)
	if err := s.notifyAudit(ctx, tx, actor, f.Control.ID, []string{owner, planner}, AuditNotice{Event: "finding_closed", Title: f.Title, Finding: id}); err != nil {
		return nil, err
	}
	return s.oneFinding(ctx, tx, actor, id)
}

// Findings elenca i rilievi di un incarico.
func (s *Service) Findings(ctx context.Context, tx pgx.Tx, actor engine.Actor, engID string) ([]Finding, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	if !core.UuidRe.MatchString(engID) {
		return nil, engine.ErrNotFound
	}
	return s.findings(ctx, tx, actor, findingFilter{engagement: engID})
}
