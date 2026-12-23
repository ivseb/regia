package testmgmt

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/modules"
	"strings"
	"time"
)

// Condition è la riserva di un collaudo: un difetto accettato con motivazione (Rationale), soluzione
// temporanea (Workaround), responsabile, verificatore, versione e scadenza (AAAA-MM-GG). Con ID valorizzato la
// stessa struttura chiude la riserva, con la prova (Evidence).
type Condition struct {
	ID         string `json:"id"`
	Defect     string `json:"defect"`
	Owner      string `json:"owner"`
	Verifier   string `json:"verifier"`
	Rationale  string `json:"rationale"`
	Workaround string `json:"workaround"`
	Due        string `json:"due"`
	Version    string `json:"version"`
	Evidence   string `json:"evidence"`
	Reason     string `json:"reason"`
}

// SetCondition propone una nuova riserva sul ciclo di collaudo (senza ID) oppure chiude quella indicata (con
// ID, e Evidence obbligatoria). Per proporla serve scrivere i test; difetto, responsabile e verificatore
// devono essere identificativi validi e motivazione, soluzione temporanea e versione non vuote. Registra
// l'audit col motivo.
func (s *Service) SetCondition(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, c Condition) error {
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	if c.ID != "" {
		return closeCondition(ctx, tx, a, id, c)
	}
	if !a.Has(PermWrite) && !engine.ActsAsAdmin(a) {
		return engine.ErrForbidden
	}
	if !engine.IsUUID(c.Defect) || !engine.IsUUID(c.Owner) || !engine.IsUUID(c.Verifier) ||
		strings.TrimSpace(c.Rationale) == "" || strings.TrimSpace(c.Workaround) == "" || strings.TrimSpace(c.Version) == "" {
		return planError(ctx)
	}
	if _, err := time.Parse(time.DateOnly, c.Due); err != nil {
		return planError(ctx)
	}
	if err := planAudit(ctx, tx, a, id, "testing.condition.propose", c.Reason); err != nil {
		return err
	}
	if err := s.prepareCondition(ctx, tx, a, id, c); err != nil {
		return err
	}
	n, err := testsql.New(tx).ProposeCondition(ctx, testsql.ProposeConditionParams{CycleID: id, DefectID: c.Defect, OwnerID: c.Owner,
		VerifierID: c.Verifier, Rationale: c.Rationale, Workaround: c.Workaround, Version: c.Version, Due: c.Due})
	if err != nil {
		return err
	}
	if n != 1 {
		return planError(ctx)
	}
	return nil
}

func closeCondition(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, c Condition) error {
	if strings.TrimSpace(c.Evidence) == "" || !engine.IsUUID(c.ID) {
		return planError(ctx)
	}
	if err := planAudit(ctx, tx, a, id, "testing.condition.close", c.Reason); err != nil {
		return err
	}
	n, err := testsql.New(tx).CloseCondition(ctx, testsql.CloseConditionParams{ID: c.ID, CycleID: id, MemberID: a.MemberID, Evidence: c.Evidence, IsAdmin: engine.ActsAsAdmin(a)})
	if err == nil && n != 1 {
		return planError(ctx)
	}
	return err
}

// Una riserva copre soltanto il fallimento associato a quel difetto. Non può
// trasformare un blocco, un requisito scoperto o una prova mancante in un esito positivo.
func conditionReady(ctx context.Context, tx pgx.Tx, id string, exit *ExitResult) (bool, error) {
	for _, l := range exit.Lines {
		if !l.Ok && l.Key != "failed" && l.Key != "defects_medium" {
			return false, nil
		}
	}
	r, err := testsql.New(tx).ConditionReadiness(ctx, id)
	if err != nil {
		return false, err
	}
	if r.Configured {
		return r.Ready, nil
	}
	return exit.Met, nil
}

func conditionSnapshot(ctx context.Context, tx pgx.Tx, id string) (json.RawMessage, error) {
	raw, err := testsql.New(tx).ConditionSnapshot(ctx, id)
	return json.RawMessage(raw), err
}

func init() {
	deadlines.Register(deadlines.Source{Kind: "acceptance_condition", Label: i18n.T(i18n.It, "programs.condition"), Modules: []string{modules.Testing}, Load: conditionDeadlines})
}
func conditionDeadlines(ctx context.Context, tx pgx.Tx, a engine.Actor, today time.Time) ([]deadlines.Item, error) {
	if a.MemberID == "" {
		return nil, nil
	}
	rows, err := testsql.New(tx).ConditionDeadlines(ctx, testsql.ConditionDeadlinesParams{MemberID: a.MemberID, IsAdmin: engine.ActsAsAdmin(a)})
	if err != nil {
		return nil, err
	}
	out := make([]deadlines.Item, len(rows))
	for i, r := range rows {
		out[i] = deadlines.DueItem("acceptance_condition", r.ID, r.ExternalID, r.Summary, r.DueOn, today)
		out[i].OwnerID, out[i].Owner, out[i].Ref = r.OwnerID, r.DisplayName, r.CycleID
	}
	return out, nil
}

func (s *Service) prepareCondition(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, c Condition) error {
	row, err := testsql.New(tx).LockCycleForCondition(ctx, testsql.LockCycleForConditionParams{CycleID: id, DefectID: c.Defect})
	if err != nil {
		return planError(ctx)
	}
	if _, err = s.eng.Get(ctx, tx, a, row.ProjectID); err != nil {
		return err
	}
	if row.Renewing && (row.AcceptanceStatus == AcceptSigned || row.AcceptanceStatus == AcceptRequested) {
		return s.decayAcceptance(ctx, tx, a, id, c.Defect)
	}
	return nil
}

// Il firmatario può non leggere il backlog. Ricalcoliamo i criteri dal punto
// di vista di chi ha presentato il ciclo. Il punto di ripristino isola la
// visibilità e all'esterno esce soltanto l'esito della verifica.
func (s *Service) verifyDecision(ctx context.Context, tx pgx.Tx, id, request string) error {
	check, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = check.Rollback(ctx) }()
	q := testsql.New(check)
	if _, err = q.DecisionViewer(ctx, request); err != nil {
		return planError(ctx)
	}
	exit, err := s.CycleExit(ctx, check, id)
	if err != nil {
		return err
	}
	ready, err := conditionReady(ctx, check, id, exit)
	if err != nil {
		return err
	}
	if !ready {
		return planError(ctx)
	}
	pending, err := q.HasPendingFinalGaps(ctx, id)
	if err != nil {
		return err
	}
	if pending {
		return planError(ctx)
	}
	return check.Rollback(ctx)
}
