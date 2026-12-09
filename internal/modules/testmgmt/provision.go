package testmgmt

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// Provision configura il modulo in un tenant (idempotente): tipo «test_case» negli spazi di
// lavoro che hanno le story, relazione «verifies», ruoli e processo di partenza.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	exec := func(sql string, args ...any) error { _, err := tx.Exec(ctx, sql, args...); return err }
	lang, err := i18n.TenantLang(ctx, tx)
	if err != nil {
		return err
	}
	var typeID string
	err = tx.QueryRow(ctx, "select id from element_types where key = $1", CaseType).Scan(&typeID)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = exec(`insert into element_types (tenant_id, id, key, name, module, extension, is_system) values (app_tenant(), $1, $2, $3, 'devsecops', 'test_case', true)`,
			typeID, CaseType, i18n.Name(lang, "Caso di test"))
	}
	if err != nil {
		return err
	}
	// Negli spazi di lavoro dove ci sono le story: i casi stanno accanto a ciò che verificano.
	if err := exec(`insert into space_types (tenant_id, space_id, type_id)
		select app_tenant(), st.space_id, $1 from space_types st join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
		where t.key = 'story' on conflict do nothing`, typeID); err != nil {
		return err
	}
	if err := exec(`insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system, impact_direction, source_type_ids)
		values (app_tenant(), $1, $2, $3, $4, true, 'none', array[$5::uuid])
		on conflict do nothing`, db.NewID(), RelVerifies, i18n.Name(lang, "verifica"), i18n.Name(lang, "è verificato da"), typeID); err != nil {
		return err
	}
	for _, r := range rbac.SystemRoles {
		if r.Key != "test_manager" && r.Key != "tester" {
			continue
		}
		if err := exec(`insert into roles (tenant_id, id, key, name, permissions) values (app_tenant(), $1, $2, $3, $4)
			on conflict (tenant_id, key) where key is not null do nothing`, db.NewID(), r.Key, i18n.Name(lang, r.Name), r.Permissions); err != nil {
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
		var has bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
			where t.key = $1)`, b.Type).Scan(&has); err != nil {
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

// Setup prepara il modulo in un tenant esistente (testing.admin o tenant.admin).
func (s *Service) Setup(ctx context.Context, tx pgx.Tx, actor engine.Actor) (map[string]bool, error) {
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
	return map[string]bool{"ready": true}, nil
}
