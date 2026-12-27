package architecture

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Component è un'applicazione dentro un asset logico: Relation dice se ne fa parte (composed_of) o la usa (uses).
type Component struct {
	ApplicationID string  `json:"application_id"`
	Key           string  `json:"key"`
	Code          *string `json:"code"` // codice di catalogo (APP-MOB): in evidenza nelle viste
	Name          string  `json:"name"`
	Relation      string  `json:"relation"` // composed_of | uses
	Team          *string `json:"team"`
	Criticality   *string `json:"criticality"`
}

// Asset è un asset logico del catalogo (prodotto, servizio, canale, capability o altro) con le applicazioni che lo compongono.
type Asset struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Kind        string      `json:"kind"`
	State       string      `json:"state"`
	OwnerUnitID *string     `json:"owner_unit_id"`
	OwnerUnit   *string     `json:"owner_unit"`
	Answers     string      `json:"answers"` // chi ne risponde: la prima persona o il primo gruppo con un ruolo, altrimenti l'unità; vuoto se nessuno
	Components  []Component `json:"components"`
}

// Assets elenca gli asset logici con i loro componenti; elenco vuoto, mai nil, se non ce ne sono.
func (s *Service) Assets(ctx context.Context, tx pgx.Tx) ([]Asset, error) {
	q := archsql.New(tx)
	rows, err := q.ListAssets(ctx)
	if err != nil || len(rows) == 0 {
		return []Asset{}, err
	}
	list := make([]Asset, len(rows))
	idx := map[string]int{}
	ids := make([]string, len(rows))
	for i, r := range rows {
		list[i] = Asset{ID: r.ID, Key: r.Ref, Name: r.Title, Description: r.BodyText, Kind: r.Kind, State: r.State,
			OwnerUnitID: r.OwnerUnitID, OwnerUnit: r.OwnerUnit, Components: []Component{}}
		idx[r.ID], ids[i] = i, r.ID
	}
	comps, err := q.AssetComponents(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range comps {
		a := &list[idx[c.AssetID]]
		a.Components = append(a.Components, Component{ApplicationID: c.ID, Key: c.Ref, Code: c.Code, Name: c.Title, Relation: c.Relation,
			Team: c.Team, Criticality: c.Criticality})
	}
	owners, err := q.LandscapeOwners(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, o := range owners {
		if a := &list[idx[o.ElementID]]; a.Answers == "" {
			a.Answers = o.Holder
		}
	}
	for i := range list {
		if list[i].Answers == "" {
			list[i].Answers = sqlval.Deref(list[i].OwnerUnit)
		}
	}
	return list, nil
}

// AssetInput è la creazione di un asset logico. Kind assente vale «product»; OwnerUnitID è l'unità organizzativa responsabile, facoltativa.
type AssetInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	OwnerUnitID string `json:"owner_unit_id"`
}

var assetKinds = map[string]bool{"product": true, "service": true, "channel": true, "capability": true, "other": true}

// CreateAsset crea un asset logico e ne avvia il processo; serve PermWrite. Restituisce l'id dell'elemento.
// Un'unità responsabile inesistente è un errore di validazione.
func (s *Service) CreateAsset(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AssetInput) (string, error) {
	if !actor.Has(PermWrite) {
		return "", engine.ErrForbidden
	}
	return s.createAsset(ctx, tx, actor, in)
}

func (s *Service) createAsset(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AssetInput) (string, error) {
	if in.Kind == "" {
		in.Kind = "product"
	}
	if !assetKinds[in.Kind] {
		return "", engine.InvalidValue("kind", "tipo non ammesso (product, service, channel, capability, other)")
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: AssetType, Title: in.Name, BodyText: in.Description,
		UnitID: strings.TrimSpace(in.OwnerUnitID), DeferStart: true})
	if err != nil {
		return "", err
	}
	if err := archsql.New(tx).InsertLogicalAsset(ctx, archsql.InsertLogicalAssetParams{ElementID: el.ID, Kind: in.Kind,
		OwnerUnitID: optionalNonBlank(in.OwnerUnitID)}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return "", engine.InvalidCode("validation.org_unit_not_found", "owner_unit_id", "unità organizzativa inesistente")
		}
		return "", err
	}
	_, err = s.eng.StartProcess(ctx, tx, actor, el)
	return el.ID, err
}

func assetByName(ctx context.Context, tx pgx.Tx, name string) (string, error) {
	id, err := archsql.New(tx).LogicalAssetByName(ctx, strings.TrimSpace(name))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// relate crea una relazione (idempotente) e la registra nella storia di entrambi gli elementi.
func relate(ctx context.Context, tx pgx.Tx, actor engine.Actor, relKey, sourceID, targetID string) (bool, error) {
	created, err := archsql.New(tx).InsertRelationByKey(ctx, archsql.InsertRelationByKeyParams{ID: db.NewID(), Key: relKey, SourceID: sourceID,
		TargetID: targetID, MemberID: optionalNonBlank(actor.MemberID)})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return false, engine.ErrNotFound
		}
		return false, err
	}
	if created == 0 {
		return false, nil
	}
	if err := engine.AddActivity(ctx, tx, sourceID, actor.MemberID, "relation", relKey, struct {
		Target string `json:"target"`
	}{targetID}, nil); err != nil {
		return false, err
	}
	return true, engine.AddActivity(ctx, tx, targetID, actor.MemberID, "relation", relKey+".inverse", struct {
		Source string `json:"source"`
	}{sourceID}, nil)
}

func unrelate(ctx context.Context, tx pgx.Tx, actor engine.Actor, relKeys []string, sourceID, targetID string) error {
	deleted, err := archsql.New(tx).DeleteRelationsByKeys(ctx, archsql.DeleteRelationsByKeysParams{Keys: relKeys, SourceID: sourceID, TargetID: targetID})
	if err != nil {
		return err
	}
	if deleted == 0 {
		return engine.ErrNotFound
	}
	return engine.AddActivity(ctx, tx, sourceID, actor.MemberID, "relation", "removed", nil, struct {
		Target string `json:"target"`
	}{targetID})
}

func isType(ctx context.Context, tx pgx.Tx, id, typeKey string) (bool, error) {
	return archsql.New(tx).ElementHasType(ctx, archsql.ElementHasTypeParams{ID: id, TypeKey: typeKey})
}

// AddComponent collega un'applicazione a un asset logico (composto da / usa).
func (s *Service) AddComponent(ctx context.Context, tx pgx.Tx, actor engine.Actor, assetID, appID, rel string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	if rel == "" {
		rel = RelComposedOf
	}
	if rel != RelComposedOf && rel != RelUses {
		return engine.InvalidValue("relation", "relazione non ammessa (composed_of, uses)")
	}
	if ok, err := isType(ctx, tx, assetID, AssetType); err != nil || !ok {
		return firstErr(err, engine.ErrNotFound)
	}
	if ok, err := isType(ctx, tx, appID, AppType); err != nil || !ok {
		return firstErr(err, engine.NotFound("application_id", "application", "applicazione inesistente"))
	}
	// Una sola relazione tra asset e applicazione: si sostituisce l'altra.
	_ = archsql.New(tx).DeleteOtherCompositions(ctx, archsql.DeleteOtherCompositionsParams{KeepKey: rel, SourceID: assetID, TargetID: appID})
	_, err := relate(ctx, tx, actor, rel, assetID, appID)
	return err
}

// RemoveComponent toglie il legame tra asset e applicazione, qualunque sia (composed_of o uses); serve PermWrite.
func (s *Service) RemoveComponent(ctx context.Context, tx pgx.Tx, actor engine.Actor, assetID, appID string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	return unrelate(ctx, tx, actor, []string{RelComposedOf, RelUses}, assetID, appID)
}

func firstErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

// describeFacts dà nomi e valori suggeriti ai fatti del modulo, per l'editor dei processi.
func describeFacts(eng *engine.Service) {
	crit := []string{"low", "medium", "high", "critical"}
	eng.DescribeFacts(RequestType,
		engine.FactInfo{Key: "asset", Name: "Asset citati", Kind: "text"},
		engine.FactInfo{Key: "applications", Name: "Applicazioni impattate", Kind: "text"},
		engine.FactInfo{Key: "team", Name: "Team coinvolti", Kind: "text"},
		engine.FactInfo{Key: "data_classification", Name: "Classificazione dei dati", Kind: "text", Values: DataKinds, ValueNames: dataKindValueNames, Aliases: slices.Sorted(maps.Values(dataKindNames))},
		engine.FactInfo{Key: "max_criticality", Name: "Criticità massima delle applicazioni", Kind: "text", Values: crit, ValueNames: critNames, Aliases: engine.CriticalityAliases},
		engine.FactInfo{Key: "critical_function", Name: "Tocca una funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "impacts", Name: "Impatti sulle applicazioni", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "impacts_to_estimate", Name: "Impatti ancora da stimare", Kind: "number", Example: "0"},
	)
	eng.InputFacts(ImpactType, "application", "team", "tipo_intervento", "person_days", "cost")
	eng.InputFacts(AppType, "code", "criticality", "critical_function", "data_classification", "hosting", "team")
	eng.DescribeFacts(ImpactType,
		engine.FactInfo{Key: "application", Name: "Applicazione", Kind: "text"},
		engine.FactInfo{Key: "team", Name: "Team", Kind: "text"},
		engine.FactInfo{Key: "tipo_intervento", Name: "Tipo di intervento", Kind: "text",
			Values: []string{"new", "change", "config", "decommission", "none", "verify", "pending"}, ValueNames: changeKinds, Aliases: slices.Sorted(maps.Values(changeKinds))},
		engine.FactInfo{Key: "person_days", Name: "Giornate stimate", Kind: "number"},
		engine.FactInfo{Key: "cost", Name: "Costo (euro)", Kind: "number"},
		engine.FactInfo{Key: "criticality", Name: "Criticità dell'applicazione", Kind: "text", Values: crit, ValueNames: critNames, Aliases: engine.CriticalityAliases},
		engine.FactInfo{Key: "critical_function", Name: "Funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "request", Name: "Richiesta", Kind: "text"},
	)
	eng.DescribeFacts(AppType,
		engine.FactInfo{Key: "code", Name: "Codice", Kind: "text"},
		engine.FactInfo{Key: "criticality", Name: "Criticità", Kind: "text", Values: crit, ValueNames: critNames, Aliases: engine.CriticalityAliases},
		engine.FactInfo{Key: "critical_function", Name: "Funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "data_classification", Name: "Classificazione dei dati", Kind: "text", Values: DataKinds, ValueNames: dataKindValueNames, Aliases: slices.Sorted(maps.Values(dataKindNames))},
		engine.FactInfo{Key: "hosting", Name: "Hosting", Kind: "text"},
		engine.FactInfo{Key: "team", Name: "Team", Kind: "text"},
		engine.FactInfo{Key: "asset", Name: "Asset", Kind: "text"},
	)
}

// AssetPatch è la modifica di un asset logico: un campo assente resta com'è, OwnerUnitID vuoto toglie chi ne risponde.
type AssetPatch struct {
	Kind        *string `json:"kind"`
	OwnerUnitID *string `json:"owner_unit_id"`
}

// UpdateAsset cambia il tipo (prodotto, servizio, canale...) di un asset logico o l'unità che ne risponde. Stesso permesso
// della creazione.
func (s *Service) UpdateAsset(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in AssetPatch) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	old, err := archsql.New(tx).LogicalAssetFacts(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if in.Kind != nil && *in.Kind != old.Kind {
		if err := setAssetKind(ctx, tx, actor, id, old.Kind, *in.Kind); err != nil {
			return err
		}
	}
	if in.OwnerUnitID != nil && *in.OwnerUnitID != sqlval.Deref(old.OwnerUnitID) {
		return setAssetOwner(ctx, tx, actor, id, sqlval.Deref(old.OwnerUnit), *in.OwnerUnitID)
	}
	return nil
}

func setAssetKind(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, old, kind string) error {
	if !assetKinds[kind] {
		return engine.InvalidValue("kind", "tipo non ammesso (product, service, channel, capability, other)")
	}
	if err := archsql.New(tx).SetLogicalAssetKind(ctx, archsql.SetLogicalAssetKindParams{ElementID: id, Kind: kind}); err != nil {
		return err
	}
	return assetChanged(ctx, tx, actor, id, "kind", old, kind)
}

func setAssetOwner(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, old, unit string) error {
	name, err := archsql.New(tx).SetLogicalAssetOwner(ctx, archsql.SetLogicalAssetOwnerParams{ElementID: id, OwnerUnitID: optionalNonBlank(unit)})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") || strings.Contains(err.Error(), "uuid") {
			return engine.InvalidCode("validation.org_unit_not_found", "owner_unit_id", "unità organizzativa inesistente")
		}
		return err
	}
	return assetChanged(ctx, tx, actor, id, "owner_unit", old, name)
}

// assetChanged lascia il cambio nella storia dell'asset e nel registro.
func assetChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, field, from, to string) error {
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "field", field, to, from); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "architecture.asset." + field, EntityType: AssetType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		From string `json:"from"`
		To   string `json:"to"`
	}{from, to})
}
