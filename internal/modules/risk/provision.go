package risk

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/db"
)

//go:embed starter/*.json
var starters embed.FS

var processFiles = []string{"risk_standard.json", "incident_standard.json", "ict_provider_standard.json"}

var spaces = []struct{ key, name, kind string }{
	{core.RiskSpace, "Rischi ICT", "compliance"},
	{core.IncidentSpace, "Incidenti", "service"},
	{core.ProviderSpace, "Fornitori ICT", "compliance"},
}

var types = []struct{ key, name, ext, space string }{
	{core.RiskType, "Rischio ICT", "risk", core.RiskSpace},
	{core.IncidentType, "Incidente", "incident", core.IncidentSpace},
	{core.ProviderType, "Fornitore ICT", "ict_provider", core.ProviderSpace},
}

var roles = []struct{ key, name string }{
	{core.RoleRiskOwner, "Titolare del rischio"},
	{core.RoleRiskCommittee, "Comitato rischi"},
	{core.RoleIncidentLead, "Responsabile dell'incidente"},
	{core.RoleIncidentTeam, "Gestione incidenti"},
	{core.RoleProviderOwner, "Referente del fornitore"},
}

var relationTypes = []struct{ key, out, in string }{
	{core.RelRiskOf, "riguarda", "è esposto al rischio"},
	{core.RelMitigates, "mitiga", "è mitigato da"},
	{core.RelProvidedBy, "è fornita da", "fornisce"},
	{core.RelImpacts, "ha impattato", "è stata impattata da"},
	{core.RelMaterializes, "concretizza il rischio", "si è concretizzato in"},
	{core.RelCorrective, "azione correttiva di", "ha l'azione correttiva"},
}

// Provision configura il modulo in un tenant. È idempotente e va eseguito dopo
// architecture (applicazioni e asset) e, per le azioni correttive, dopo work:
//   - spazi RIS, INC e FOR con i tipi risk, incident e ict_provider;
//   - ruoli sugli elementi, gruppi "Risk management" e "Incident management", relazioni;
//   - il task ammesso nello spazio degli incidenti (azioni correttive senza team);
//   - processi dei pacchetti di partenza;
//   - la prima volta, il pacchetto di configurazione (matrice 5×5, impostazioni, politica di
//     accettazione, schemi DORA e NIS2).
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, true)
}

// ProvisionBase è Provision senza i gruppi del modulo: rischi e incidenti nascono senza regole che li affidino a
// qualcuno e l'accettazione la decide sempre il titolare del rischio.
func ProvisionBase(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, false)
}

// ProvisionStructure aggiunge a un'organizzazione già pronta i gruppi del modulo, le regole che affidano loro rischi e
// incidenti e la firma del comitato sui rischi alti, se la politica di accettazione è ancora quella senza comitato.
func ProvisionStructure(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	if err := insertGroups(ctx, risksql.New(tx)); err != nil {
		return err
	}
	eng := engine.New()
	s := Register(eng, approval.Register(eng))
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	for _, f := range processFiles {
		b, err := starterBundle(f)
		if err != nil {
			return err
		}
		if err := eng.AddGroupActions(ctx, tx, actor, b, "Gruppi che seguono rischi e incidenti"); err != nil {
			return err
		}
	}
	p, err := starterPackage()
	if err != nil {
		return err
	}
	now, err := s.GetPolicy(ctx, tx)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(now.Rules, withoutCommittee(p.AcceptancePolicy)) {
		return nil
	}
	_, err = s.UpdatePolicy(ctx, tx, actor, p.AcceptancePolicy)
	return err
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

func starterPackage() (*config.Package, error) {
	raw, err := starters.ReadFile("starter/risks_standard.json")
	if err != nil {
		return nil, err
	}
	return config.ParsePackage(raw)
}

// withoutCommittee è la politica di accettazione di chi non ha un comitato rischi: decide il titolare del rischio.
func withoutCommittee(rules []approval.Rule) []approval.Rule {
	return approval.WithoutOffices(rules, approval.Approver{Role: core.RoleRiskOwner})
}

func insertGroups(ctx context.Context, q *risksql.Queries) error {
	for _, g := range []string{core.GroupRisk, core.GroupIncident} {
		if err := q.InsertGroup(ctx, risksql.InsertGroupParams{ID: db.NewID(), Name: g}); err != nil {
			return err
		}
	}
	return nil
}

func provision(ctx context.Context, tx pgx.Tx, adminMemberID string, groups bool) error {
	q := risksql.New(tx)
	if err := provisionObjects(ctx, q, adminMemberID); err != nil {
		return err
	}
	if groups {
		if err := insertGroups(ctx, q); err != nil {
			return err
		}
	}
	// Un motore con le azioni di questo modulo (e quelle già pubblicate da altri, come
	// segnaposto) per validare i processi di partenza.
	eng := engine.New()
	ap := approval.Register(eng)
	s := Register(eng, ap)
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	for _, f := range processFiles {
		b, err := starterBundle(f)
		if err != nil {
			return err
		}
		if !groups {
			engine.WithoutGroupActions(b.Definition)
		}
		has, err := q.HasProcessForType(ctx, b.Type)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		known := eng.ActionKinds()
		for _, r := range b.Definition.Rules {
			for _, a := range r.Actions {
				if !slices.Contains(known, a.Kind) {
					eng.Action(a.Kind, func(context.Context, pgx.Tx, engine.Actor, *engine.Element, engine.Action) (string, error) {
						return "", engine.ErrNoEffect
					})
					known = append(known, a.Kind)
				}
			}
		}
		if _, problems, err := eng.Import(ctx, tx, actor, b, true); err != nil {
			return fmt.Errorf("processo %s: %w %v", f, err, problems)
		}
	}
	configured, err := q.HasRiskConfiguration(ctx)
	if err != nil {
		return err
	}
	if configured {
		return nil
	}
	p, err := starterPackage()
	if err != nil {
		return err
	}
	if !groups {
		p.AcceptancePolicy = withoutCommittee(p.AcceptancePolicy)
	}
	if _, err := s.Import(ctx, tx, actor, p); err != nil {
		return fmt.Errorf("pacchetto dei rischi: %w", err)
	}
	return nil
}

// provisionObjects crea spazi, tipi, ruoli e relazioni del modulo, uno alla volta e in
// quest'ordine perché i tipi si collegano agli spazi appena creati.
func provisionObjects(ctx context.Context, q *risksql.Queries, adminMemberID string) error {
	for _, sp := range spaces {
		if err := q.InsertSpace(ctx, risksql.InsertSpaceParams{ID: db.NewID(), Key: sp.key, Name: sp.name, Kind: sp.kind, LeadID: &adminMemberID}); err != nil {
			return err
		}
	}
	for _, t := range types {
		typeID, err := q.ElementTypeID(ctx, t.key)
		if errors.Is(err, pgx.ErrNoRows) {
			typeID = db.NewID()
			err = q.InsertElementType(ctx, risksql.InsertElementTypeParams{ID: typeID, Key: t.key, Name: t.name, Extension: &t.ext})
		}
		if err != nil {
			return err
		}
		if err := q.LinkSpaceType(ctx, risksql.LinkSpaceTypeParams{TypeID: typeID, SpaceKey: t.space}); err != nil {
			return err
		}
	}
	// Le azioni correttive senza team stanno nello spazio degli incidenti (se il work
	// management c'è: altrimenti il tipo task arriva con il suo provisioning successivo).
	if err := q.LinkSpaceTypeByKey(ctx, risksql.LinkSpaceTypeByKeyParams{SpaceKey: core.IncidentSpace, TypeKey: core.TaskType}); err != nil {
		return err
	}
	for _, r := range roles {
		if err := q.InsertObjectRole(ctx, risksql.InsertObjectRoleParams{ID: db.NewID(), Key: &r.key, Name: r.name}); err != nil {
			return err
		}
		// Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
		if err := q.AllowObjectScope(ctx, r.key); err != nil {
			return err
		}
	}
	for _, r := range relationTypes {
		if err := q.InsertRelationType(ctx, risksql.InsertRelationTypeParams{ID: db.NewID(), Key: r.key, OutwardName: r.out, InwardName: r.in}); err != nil {
			return err
		}
	}
	return nil
}
