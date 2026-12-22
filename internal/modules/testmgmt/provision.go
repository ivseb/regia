package testmgmt

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// Provision configura il modulo in un tenant (idempotente): tipo «test_case» negli spazi di
// lavoro che hanno le story, relazione «verifies», ruoli e processo di partenza.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	q := testsql.New(tx)
	lang, err := i18n.TenantLang(ctx, tx)
	if err != nil {
		return err
	}
	typeID, err := q.CaseTypeID(ctx, CaseType)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = q.InsertCaseType(ctx, testsql.InsertCaseTypeParams{ID: typeID, Key: CaseType, Name: i18n.Name(lang, "Caso di test")})
	}
	if err != nil {
		return err
	}
	// Negli spazi di lavoro dove ci sono le story: i casi stanno accanto a ciò che verificano.
	if err := q.AddCaseTypeToStorySpaces(ctx, typeID); err != nil {
		return err
	}
	if err := q.InsertVerifiesRelation(ctx, testsql.InsertVerifiesRelationParams{ID: db.NewID(), Key: RelVerifies,
		OutwardName: i18n.Name(lang, "verifica"), InwardName: i18n.Name(lang, "è verificato da"), TypeID: typeID}); err != nil {
		return err
	}
	for _, r := range rbac.SystemRoles {
		if r.Key != "test_manager" && r.Key != "tester" {
			continue
		}
		if err := q.InsertTestRole(ctx, testsql.InsertTestRoleParams{ID: db.NewID(), Key: &r.Key, Name: i18n.Name(lang, r.Name), Permissions: r.Permissions}); err != nil {
			return err
		}
	}
	// Chi firma l'accettazione del business: di partenza il responsabile di business del progetto.
	if _, err := approval.EnsureStagePolicy(ctx, tx, StageAcceptance, defaultAcceptancePolicy()); err != nil {
		return err
	}
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	imp := engine.New()
	for _, f := range starterFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			return err
		}
		b, err := engine.ParseBundle(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		has, err := q.HasProcessForType(ctx, b.Type)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, problems, err := imp.Import(ctx, tx, actor, b, true); err != nil {
			return fmt.Errorf("pacchetto %s: %w %v", f, err, problems)
		}
	}
	return nil
}

// SetupResult è la risposta della preparazione del modulo.
type SetupResult struct {
	Ready bool `json:"ready"`
}

// Setup prepara il modulo in un tenant esistente (testing.admin o tenant.admin).
func (s *Service) Setup(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*SetupResult, error) {
	if !can(actor).Admin {
		return nil, engine.ErrForbidden
	}
	if err := Provision(ctx, tx, actor.MemberID); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.setup", EntityType: "testing",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return &SetupResult{Ready: true}, nil
}
