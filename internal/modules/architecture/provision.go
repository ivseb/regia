package architecture

import (
	"context"
	"embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/db"
)

const (
	// SpaceKey è la chiave dello spazio del catalogo di architettura.
	SpaceKey = "ARC"
	// AssetType è il tipo di elemento dell'asset logico.
	AssetType = "logical_asset"
	// AppType è il tipo di elemento dell'applicazione.
	AppType = "application"
	// ImpactType è il tipo di elemento dell'impatto di una richiesta su un'applicazione; sta nello spazio delle richieste.
	ImpactType = "impact"
	// RequestType è il tipo di elemento della richiesta di business, definito dal modulo del demand.
	RequestType = "business_request" // tipo del modulo demand
	// RequestSpace è la chiave dello spazio delle richieste di business.
	RequestSpace = "DEM"

	// RelComposedOf è la relazione asset logico → applicazione che lo compone.
	RelComposedOf = "composed_of"
	// RelUses è la relazione asset logico → applicazione che usa senza farne parte.
	RelUses = "uses"
	// RelConcerns è la relazione richiesta → asset logico citato.
	RelConcerns = "concerns"
	// RelDependsOn è la dipendenza generica tra due impatti della stessa richiesta.
	RelDependsOn = "depends_on"
)

//go:embed starter/*.json
var starters embed.FS

var types = []struct{ key, name, module, ext, space string }{
	{AssetType, "Asset logico", "architecture", "logical_asset", SpaceKey},
	{AppType, "Applicazione", "architecture", "application", SpaceKey},
	{ImpactType, "Impatto", "strategy", "impact", RequestSpace},
}

var relationTypes = []struct{ key, out, in string }{
	{RelComposedOf, "è composto da", "fa parte di"},
	{RelUses, "usa", "è usata da"},
	{RelConcerns, "riguarda", "è citato da"},
	{RelDependsOn, "dipende da", "è prerequisito di"},
}

var roles = []struct{ key, name string }{
	{"technical_analyst", "Analista tecnico"},
	{"team_lead", "Referente del team"},
	{"architect", "Architetto"},
}

// Provision configura il modulo in un tenant. È idempotente e va eseguito dopo quello
// del demand (gli impatti stanno nello spazio delle richieste).
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, true)
}

// ProvisionBase è Provision senza il gruppo del demand management: gli impatti nascono senza una regola che li affidi.
func ProvisionBase(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, false)
}

// ProvisionStructure aggiunge a un'organizzazione già pronta il gruppo del demand management e la regola che gli affida gli impatti.
func ProvisionStructure(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	if err := archsql.New(tx).CreateDemandGroup(ctx, db.NewID()); err != nil {
		return err
	}
	b, err := starterBundle("impact_standard.json")
	if err != nil {
		return err
	}
	return engine.New().AddGroupActions(ctx, tx, engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}, b, "Gruppi che seguono gli impatti")
}

func starterBundle(file string) (*engine.Bundle, error) {
	raw, err := starters.ReadFile("starter/" + file)
	if err != nil {
		return nil, err
	}
	b, err := engine.ParseBundle(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return b, nil
}

func provision(ctx context.Context, tx pgx.Tx, adminMemberID string, groups bool) error {
	q := archsql.New(tx)
	if err := provisionCatalog(ctx, q, adminMemberID); err != nil {
		return err
	}
	for _, r := range roles {
		if err := q.CreateObjectRole(ctx, archsql.CreateObjectRoleParams{ID: db.NewID(), Key: r.key, Name: r.name}); err != nil {
			return err
		}
		// Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
		if err := q.AllowRoleOnObjects(ctx, r.key); err != nil {
			return err
		}
	}
	if groups {
		// Il gruppo Demand management serve alla regola del pacchetto degli impatti.
		if err := q.CreateDemandGroup(ctx, db.NewID()); err != nil {
			return err
		}
	}
	if err := importStarters(ctx, tx, q, adminMemberID, groups); err != nil {
		return err
	}
	// Architettura enterprise: capability, tipi di dipendenza, impostazioni (ea.go).
	return provisionEA(ctx, tx, adminMemberID)
}

// provisionCatalog crea lo spazio, i tipi di elemento e i tipi di relazione del modulo.
func provisionCatalog(ctx context.Context, q *archsql.Queries, adminMemberID string) error {
	_, err := q.SpaceByKey(ctx, SpaceKey)
	if errors.Is(err, pgx.ErrNoRows) {
		err = q.CreateArchitectureSpace(ctx, archsql.CreateArchitectureSpaceParams{ID: db.NewID(), Key: SpaceKey, LeadID: adminMemberID})
	}
	if err != nil {
		return err
	}
	for _, t := range types {
		typeID, err := q.ElementTypeByKey(ctx, t.key)
		if errors.Is(err, pgx.ErrNoRows) {
			typeID = db.NewID()
			err = q.CreateElementType(ctx, archsql.CreateElementTypeParams{ID: typeID, Key: t.key, Name: t.name, Module: t.module, Extension: t.ext})
		}
		if err != nil {
			return err
		}
		if err := q.LinkSpaceType(ctx, archsql.LinkSpaceTypeParams{SpaceKey: t.space, TypeID: typeID}); err != nil {
			return err
		}
	}
	for _, r := range relationTypes {
		if err := q.CreateRelationType(ctx, archsql.CreateRelationTypeParams{ID: db.NewID(), Key: r.key, OutwardName: r.out, InwardName: r.in}); err != nil {
			return err
		}
	}
	return nil
}

// importStarters importa i pacchetti di processo di serie dei tipi che non ne hanno ancora uno.
func importStarters(ctx context.Context, tx pgx.Tx, q *archsql.Queries, adminMemberID string, groups bool) error {
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	for _, f := range []string{"logical_asset_standard.json", "application_standard.json", "impact_standard.json"} {
		b, err := starterBundle(f)
		if err != nil {
			return err
		}
		if !groups {
			engine.WithoutGroupActions(b.Definition)
		}
		has, err := q.TypeHasProcess(ctx, b.Type)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, problems, err := engine.New().Import(ctx, tx, actor, b, true); err != nil {
			return fmt.Errorf("pacchetto %s: %w %v", f, err, problems)
		}
	}
	return nil
}
