package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/plan"
	"regia/internal/modules/work"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// types sono i tipi del modulo, tutti nello spazio PRJ. «Work package» e «SAL» sono i nomi di
// partenza (lessico del 2026-11-26), rinominabili in Configurazione → Tipi come gli altri.
var types = []struct{ key, name, plural string }{
	{core.TypeProgram, "Programma", "Programmi"},
	{core.TypeProject, "Progetto", "Progetti"},
	{core.TypeWorkPackage, "Work package", "Work package"},
	{core.TypeActivity, "Attività di piano", "Attività di piano"},
	{core.TypeMilestone, "Milestone", "Milestone"},
	{core.TypeDeliverable, "Deliverable", "Deliverable"},
	{core.TypeChangeRequest, "Change request", "Change request"},
	{core.TypeProgressClaim, "SAL", "SAL"},
}

// roles sono i ruoli per oggetto che il progetto usa; quelli che esistono già (demand,
// architettura) non si toccano.
var roles = []struct{ key, name string }{
	{"business_owner", "Referente di business"},
	{"project_manager", "Project manager"},
	{"sponsor", "Sponsor"},
	{"pmo", "PMO"},
	{"operations_manager", "Responsabile operations"},
	{"team_lead", "Referente del team"},
	{core.RoleSupplierContact, "Contatto del fornitore"},
	{core.RoleProgramManager, "Program manager"},
	// Più PM d'area sullo stesso progetto, ciascuno sul suo work package: lo nomina il referente del team
	// (capacità appointed_by in engine.DefaultRoleCaps).
	{core.RoleAreaPM, "PM d'area"},
}

// defaultProjectRoles: business owner, PM e sponsor obbligatori ed ereditati dalla richiesta;
// PMO facoltativo ed ereditato; responsabile operations facoltativo (projects.md §8).
var defaultProjectRoles = []struct {
	key               string
	required, inherit bool
}{
	{"business_owner", true, true},
	{"project_manager", true, true},
	{"sponsor", true, true},
	{"pmo", false, true},
	{"operations_manager", false, false},
}

// Provision configura il modulo in un tenant. È idempotente e va eseguito dopo il lavoro
// (la regola dei work package agili usa create_epic). Nei tenant esistenti porta anche le
// richieste approvate nei loro progetti, con gli impatti come work package agili: è la
// migrazione dei dati, che si esegue con «regia tenant provision».
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	q := changesql.New(tx)
	if err := provisionTypes(ctx, q, adminMemberID); err != nil {
		return err
	}
	if err := provisionRoles(ctx, q); err != nil {
		return err
	}
	if err := provisionPolicies(ctx, q); err != nil {
		return err
	}
	return provisionProcesses(ctx, tx, adminMemberID)
}

func provisionTypes(ctx context.Context, q *changesql.Queries, adminMemberID string) error {
	spaceID, err := q.SpaceID(ctx, core.SpaceKey)
	if errors.Is(err, pgx.ErrNoRows) {
		spaceID = db.NewID()
		err = q.CreateSpace(ctx, changesql.CreateSpaceParams{ID: spaceID, Key: core.SpaceKey, LeadID: sqlval.OptionalString(adminMemberID)})
	}
	if err != nil {
		return err
	}
	for _, t := range types {
		typeID, err := q.TypeID(ctx, t.key)
		if errors.Is(err, pgx.ErrNoRows) {
			typeID = db.NewID()
			err = q.CreateType(ctx, changesql.CreateTypeParams{ID: typeID, Key: t.key, Name: t.name, PluralName: &t.plural})
		}
		if err != nil {
			return err
		}
		if err := q.AddType(ctx, changesql.AddTypeParams{SpaceID: spaceID, TypeID: typeID}); err != nil {
			return err
		}
	}
	return q.AddDependencyType(ctx, db.NewID())
}

func provisionRoles(ctx context.Context, q *changesql.Queries) error {
	for _, r := range roles {
		caps := engine.DefaultCapsJSON(r.key)
		if err := q.CreateRole(ctx, changesql.CreateRoleParams{ID: db.NewID(), Key: &r.key, Name: r.name, Capabilities: caps}); err != nil {
			return err
		}
		// Se la chiave è già un ruolo di sistema, lo si rende assegnabile anche sugli elementi senza toccare ciò che l'amministratore ha già configurato.
		if err := q.ExtendRole(ctx, changesql.ExtendRoleParams{RoleKey: r.key, Capabilities: caps}); err != nil {
			return err
		}
	}
	hasRoles, err := q.HasRoles(ctx)
	if err != nil {
		return err
	}
	if !hasRoles {
		for i, r := range defaultProjectRoles {
			if _, err := q.AddRole(ctx, changesql.AddRoleParams{RoleKey: r.key, Required: r.required, InheritFromRequest: r.inherit, Ordinal: int32(i)}); err != nil {
				return err
			}
		}
	}
	return q.EnsureSettings(ctx)
}

func provisionPolicies(ctx context.Context, q *changesql.Queries) error {
	// Cancelli di fase e change request: decide lo sponsor del progetto (modificabile nelle
	// politiche di approvazione).
	for _, pol := range []struct{ stage, name string }{
		{core.GatePolicyStage, "Cancello di fase del progetto"},
		{core.CRPolicyStage, "Change request del progetto"},
	} {
		hasPolicy, err := q.HasPolicy(ctx, changesql.HasPolicyParams{Key: core.TypeProject, Stage: pol.stage})
		if err != nil {
			return err
		}
		if hasPolicy {
			continue
		}
		// Senza esiti predefiniti la politica lascia al processo la scelta dello stato.
		policy := struct {
			Outcomes struct{}        `json:"outcomes"`
			Rules    []approval.Rule `json:"rules"`
		}{Rules: []approval.Rule{{Steps: []approval.Step{{Approvers: []approval.Approver{{Role: "sponsor"}}}}}}}
		rules, err := json.Marshal(policy)
		if err != nil {
			return err
		}
		if err := q.AddPolicy(ctx, changesql.AddPolicyParams{ID: db.NewID(), Name: pol.name, Stage: pol.stage, Rules: rules, TypeKey: core.TypeProject}); err != nil {
			return err
		}
	}
	return nil
}

func provisionProcesses(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	eng := engine.New()
	work.Register(eng)
	s := Register(eng, nil)
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	for _, f := range processFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			return err
		}
		b, err := engine.ParseBundle(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		has, err := changesql.New(tx).HasProcess(ctx, b.Type)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, problems, err := eng.Import(ctx, tx, actor, b, true); err != nil {
			return fmt.Errorf("pacchetto %s: %w %v", f, err, problems)
		}
	}
	if err := provisionFields(ctx, tx, eng, actor); err != nil {
		return err
	}
	return s.migrateRequests(ctx, tx, actor)
}

// provisionFields porta nel tenant il campo «Tipo di intervento» del progetto (nuovo, evolutivo maggiore,
// evolutivo minore, correttivo): una sola volta, poi è configurazione del tenant (si rinomina, si cambiano le
// opzioni, si toglie dal tipo). Se il campo c'è già, anche rinominato o archiviato, non si tocca.
func provisionFields(ctx context.Context, tx pgx.Tx, eng *engine.Service, actor engine.Actor) error {
	if has, err := changesql.New(tx).HasField(ctx); err != nil || has {
		return err
	}
	raw, err := starters.ReadFile("starter/project_fields.json")
	if err != nil {
		return err
	}
	fb, err := engine.ParseFieldsBundle(raw)
	if err != nil {
		return err
	}
	if _, err := eng.ImportFields(ctx, tx, actor, fb); err != nil {
		return fmt.Errorf("campi del progetto: %w", err)
	}
	return nil
}

// migrateRequests porta nei progetti le richieste approvate che non ne hanno ancora uno.
func (s *Service) migrateRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	ids, err := changesql.New(tx).UnassignedRequests(ctx, core.RequestType)
	if err != nil {
		return err
	}
	for _, id := range ids {
		req, err := s.Eng.Get(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		ok, err := plan.RequestApproved(ctx, tx, req)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if _, _, err := s.FromRequestElement(ctx, tx, actor, req, ""); err != nil {
			return fmt.Errorf("progetto dalla richiesta %s: %w", req.Key, err)
		}
	}
	return nil
}
