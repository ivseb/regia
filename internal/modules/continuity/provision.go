package continuity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/continuity/internal/continuitysql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

var starterFiles = []string{"bia_standard.json", "resilience_test_standard.json"}

var elementTypes = []struct{ key, name, ext string }{
	{BIAType, "Analisi d'impatto (BIA)", "bia"},
	{ResTestType, "Test di resilienza", "resilience_test"},
}

// Provision configura il modulo in un tenant (idempotente). Va dopo l'architettura (spazio ARC
// e capability) e la Knowledge (tipo pagina): i tipi sorgente della relazione dei piani si
// leggono dal tenant.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	q := continuitysql.New(tx)
	spaceOK, err := q.SpaceExists(ctx, SpaceKey)
	if err != nil {
		return err
	}
	if !spaceOK {
		return nil // senza architettura la continuità non ha su cosa lavorare
	}
	lang, err := i18n.TenantLang(ctx, tx)
	if err != nil {
		return err
	}
	if err := provisionTypes(ctx, q, lang); err != nil {
		return err
	}
	// Piani di continuità: pagina → capability o applicazione; non propaga impatti.
	if err := q.InsertPlanRelationType(ctx, continuitysql.InsertPlanRelationTypeParams{ID: db.NewID(), Key: RelPlanFor,
		OutwardName: i18n.Name(lang, "è il piano di continuità di"), InwardName: i18n.Name(lang, "ha come piano di continuità"),
		PageType: PageType, CapabilityType: CapabilityType, ApplicationType: AppType}); err != nil {
		return err
	}
	for _, r := range rbac.SystemRoles {
		if r.Key != "continuity_manager" {
			continue
		}
		if err := q.InsertRole(ctx, continuitysql.InsertRoleParams{ID: db.NewID(), Key: r.Key, Name: i18n.Name(lang, r.Name), Permissions: r.Permissions}); err != nil {
			return err
		}
	}
	if err := provisionSettings(ctx, q, lang, adminMemberID); err != nil {
		return err
	}
	return importStarters(ctx, tx, q, adminMemberID)
}

// provisionTypes crea i tipi di elemento del modulo e li ammette nello spazio ARC.
func provisionTypes(ctx context.Context, q *continuitysql.Queries, lang string) error {
	for _, t := range elementTypes {
		typeID, err := q.ElementTypeID(ctx, t.key)
		if errors.Is(err, pgx.ErrNoRows) {
			typeID = db.NewID()
			ext := t.ext
			err = q.InsertElementType(ctx, continuitysql.InsertElementTypeParams{ID: typeID, Key: t.key, Name: i18n.Name(lang, t.name), Extension: &ext})
		}
		if err != nil {
			return err
		}
		if err := q.AllowTypeInSpace(ctx, continuitysql.AllowTypeInSpaceParams{SpaceKey: SpaceKey, TypeID: typeID}); err != nil {
			return err
		}
	}
	return nil
}

// provisionSettings scrive la configurazione di partenza, con la prima riga dello storico.
func provisionSettings(ctx context.Context, q *continuitysql.Queries, lang, adminMemberID string) error {
	raw, err := json.Marshal(DefaultConfig(lang))
	if err != nil {
		return err
	}
	n, err := q.InsertSettings(ctx, continuitysql.InsertSettingsParams{Config: raw, UpdatedBy: sqlval.OptionalString(adminMemberID)})
	if err != nil {
		return err
	}
	if n == 1 {
		return q.SeedSettingsVersion(ctx, continuitysql.SeedSettingsVersionParams{Config: raw, CreatedBy: sqlval.OptionalString(adminMemberID)})
	}
	return nil
}

// importStarters importa i processi di partenza dei tipi che ancora non ne hanno uno.
func importStarters(ctx context.Context, tx pgx.Tx, q *continuitysql.Queries, adminMemberID string) error {
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	// Il motore che importa i pacchetti deve conoscere i controlli dei gate (la validazione li
	// cerca); quelli veri li registra Register sul motore del server.
	imp := engine.New()
	for _, g := range []string{"bia_complete", "test_outcome"} {
		imp.Guard(g, func(context.Context, pgx.Tx, *engine.Element) error { return nil })
	}
	for _, f := range starterFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			return err
		}
		b, err := engine.ParseBundle(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		has, err := q.HasProcessOfType(ctx, b.Type)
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

// Setup prepara il modulo in un tenant esistente (continuity.admin o tenant.admin).
func (s *Service) Setup(ctx context.Context, tx pgx.Tx, actor engine.Actor) (map[string]bool, error) {
	if !can(actor).Admin {
		return nil, engine.ErrForbidden
	}
	_, err := continuitysql.New(tx).ElementTypeID(ctx, CapabilityType)
	archOK := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if !archOK {
		return nil, engine.InvalidCode("validation.continuity.not_ready", "continuity", "serve prima l'architettura con le capability")
	}
	if err := Provision(ctx, tx, actor.MemberID); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "continuity.setup", EntityType: "continuity_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return map[string]bool{"ready": true}, nil
}
