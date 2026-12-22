package architecture

// Capability di business: gerarchia a più livelli con
// elements.parent_id, collegamenti "supportata da" (applicazioni) e "realizzata da"
// (asset logici). La mappa si costruisce nel browser dall'elenco piatto.

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/sqlval"
)

// CapabilityApp è un'applicazione che sostiene una capability, con criticità, classificazione TIME e team; Retired segna quelle dismesse.
type CapabilityApp struct {
	ID          string  `json:"id"`
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Code        *string `json:"code"`
	Criticality *string `json:"criticality"`
	DORA        bool    `json:"dora"`
	Time        *string `json:"time"`
	Team        *string `json:"team"`
	Retired     bool    `json:"retired"`
}

// CapabilityAsset è un asset logico che realizza una capability.
type CapabilityAsset struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Capability è una capacità di business nell'albero delle capability, con livello e percorso dalla radice,
// le applicazioni che la sostengono e gli asset che la realizzano.
type Capability struct {
	ID            string            `json:"id"`
	Key           string            `json:"key"`
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	Code          *string           `json:"code"`
	ParentID      *string           `json:"parent_id"`
	Level         int               `json:"level"`
	Path          []string          `json:"path"`
	Criticality   *string           `json:"criticality"`
	Position      int               `json:"position"`
	State         string            `json:"state"`
	StateCategory string            `json:"state_category"`
	OwnerUnitID   *string           `json:"owner_unit_id"`
	OwnerUnit     *string           `json:"owner_unit"`
	Apps          []CapabilityApp   `json:"applications"`
	Assets        []CapabilityAsset `json:"assets"`
}

// Capabilities restituisce tutte le capability in ordine di albero (genitore prima dei
// figli, fratelli per posizione e nome), con livello e percorso.
func (s *Service) Capabilities(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Capability, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	return capabilities(ctx, tx, "")
}

func capabilities(ctx context.Context, tx pgx.Tx, onlyID string) ([]Capability, error) {
	q := archsql.New(tx)
	rows, err := q.CapabilityTree(ctx, onlyID)
	if err != nil || len(rows) == 0 {
		return []Capability{}, err
	}
	list := make([]Capability, len(rows))
	idx := map[string]int{}
	ids := make([]string, len(rows))
	for i, r := range rows {
		list[i] = Capability{ID: r.ID, Key: r.Ref, Name: r.Title, Description: r.BodyText, Code: r.Code, ParentID: r.ParentID, Level: int(r.Level),
			Path: r.Path, Criticality: r.Criticality, Position: int(r.Position), State: r.State, StateCategory: r.StateCategory,
			OwnerUnitID: r.OwnerUnitID, OwnerUnit: r.OwnerUnit, Apps: []CapabilityApp{}, Assets: []CapabilityAsset{}}
		idx[r.ID], ids[i] = i, r.ID
	}
	links, err := q.CapabilityLinks(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		c := &list[idx[l.CapabilityID]]
		if l.TypeKey == AppType {
			c.Apps = append(c.Apps, CapabilityApp{ID: l.ID, Key: l.Ref, Name: l.Title, Code: l.Code, Criticality: l.Criticality, DORA: l.Dora,
				Time: l.TimeRating, Team: l.Team, Retired: l.Retired})
		} else {
			c.Assets = append(c.Assets, CapabilityAsset{ID: l.ID, Key: l.Ref, Name: l.Title})
		}
	}
	return list, nil
}

// parentChange è il valore del genitore nella storia dell'elemento.
type parentChange struct {
	Parent *string `json:"parent"`
}

// CapabilityInput è la creazione o la modifica di una capability: un campo nil resta invariato in modifica.
// ParentID vuoto sposta la capability alla radice; Position è tra 0 e 999999, Criticality una delle quattro scale (bassa, media, alta, critica).
type CapabilityInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Code        *string `json:"code"`
	ParentID    *string `json:"parent_id"` // "" = radice
	Criticality *string `json:"criticality"`
	Position    *int    `json:"position"`
	OwnerUnitID *string `json:"owner_unit_id"`
}

func (in *CapabilityInput) validate() error {
	if in.Criticality != nil {
		c, ok := normCriticality(*in.Criticality)
		if !ok {
			return engine.InvalidValue("criticality", "valore non ammesso (bassa, media, alta, critica)")
		}
		in.Criticality = &c
	}
	if in.Code != nil {
		c := strings.TrimSpace(*in.Code)
		if len(c) > 60 {
			return engine.TooLong("code", 60, "codice troppo lungo (massimo 60 caratteri)")
		}
		in.Code = &c
	}
	if in.Position != nil && (*in.Position < 0 || *in.Position > 999999) {
		return engine.OutOfRange("position", 0, 999999, "posizione tra 0 e 999999")
	}
	return nil
}

// CreateCapability crea una capability; serve PermWrite e il nome è obbligatorio.
func (s *Service) CreateCapability(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CapabilityInput) (*Capability, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	id, err := s.createCapability(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	return s.capability(ctx, tx, id)
}

func (s *Service) createCapability(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CapabilityInput) (string, error) {
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return "", engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	if err := in.validate(); err != nil {
		return "", err
	}
	parent := sqlval.Deref(in.ParentID)
	if parent != "" {
		if err := checkParent(ctx, tx, "", parent); err != nil {
			return "", err
		}
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: CapabilityType, Title: *in.Name,
		BodyText: sqlval.Deref(in.Description), ParentID: parent, DeferStart: true})
	if err != nil {
		return "", err
	}
	q := archsql.New(tx)
	pos := int32(0)
	if in.Position != nil {
		pos = int32(*in.Position)
	} else if pos, err = q.NextCapabilityPosition(ctx, archsql.NextCapabilityPositionParams{ParentID: optionalNonBlank(parent), ElementID: el.ID}); err != nil {
		return "", err
	}
	if err := q.InsertCapability(ctx, archsql.InsertCapabilityParams{ElementID: el.ID, Position: pos}); err != nil {
		return "", err
	}
	if err := writeCapability(ctx, tx, el.ID, in); err != nil {
		return "", err
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return "", err
	}
	return el.ID, nil
}

func writeCapability(ctx context.Context, tx pgx.Tx, id string, in CapabilityInput) error {
	var code *string
	if in.Code != nil && *in.Code != "" {
		code = in.Code
	}
	var position *int32
	if in.Position != nil {
		p := int32(*in.Position)
		position = &p
	}
	err := archsql.New(tx).WriteCapability(ctx, archsql.WriteCapabilityParams{ElementID: id, SetCode: in.Code != nil, Code: code,
		SetCriticality: in.Criticality != nil, Criticality: sqlval.Deref(in.Criticality), Position: position,
		SetOwnerUnit: in.OwnerUnitID != nil, OwnerUnitID: optionalNonBlank(sqlval.Deref(in.OwnerUnitID))})
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "ext_capability_code_uq"):
			return engine.Duplicate("code", "codice già usato da un'altra capability")
		case strings.Contains(err.Error(), "foreign key"):
			return engine.InvalidCode("validation.org_unit_not_found", "owner_unit_id", "unità organizzativa inesistente")
		}
	}
	return err
}

// checkParent verifica che il genitore sia una capability e che non si crei un ciclo
// (il genitore non può essere la capability stessa né una sua discendente) né si superi
// la profondità massima.
func checkParent(ctx context.Context, tx pgx.Tx, id, parent string) error {
	if !uuidRe.MatchString(parent) {
		return engine.NotFound("parent_id", "", "capability padre inesistente")
	}
	if ok, err := isType(ctx, tx, parent, CapabilityType); err != nil || !ok {
		return firstErr(err, engine.NotFound("parent_id", "", "capability padre inesistente"))
	}
	q := archsql.New(tx)
	up, err := q.CapabilityAncestors(ctx, archsql.CapabilityAncestorsParams{ParentID: &parent, ElementID: &id})
	if err != nil {
		return err
	}
	if up.Cycle {
		return engine.InvalidCode("validation.architecture.capability_cycle", "parent_id", "una capability non può stare dentro sé stessa o una sua sotto-capability")
	}
	var below int32
	if id != "" {
		if below, err = q.CapabilityDepthBelow(ctx, id); err != nil {
			return err
		}
	}
	if int(up.Depth)+1+int(below) > maxCapabilityDepth {
		return engine.InvalidParams("validation.architecture.capability_depth", "parent_id", map[string]any{"max": maxCapabilityDepth}, "troppi livelli (massimo %d)", maxCapabilityDepth)
	}
	return nil
}

func (s *Service) capability(ctx context.Context, tx pgx.Tx, id string) (*Capability, error) {
	list, err := capabilities(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// UpdateCapability modifica solo i campi non nil di una capability, indicata per id, chiave, codice o nome; serve PermWrite.
func (s *Service) UpdateCapability(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in CapabilityInput) (*Capability, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	n, err := resolveNode(ctx, tx, ref, []string{CapabilityType})
	if err != nil || n == nil {
		return nil, firstErr(err, engine.ErrNotFound)
	}
	el, err := s.eng.Get(ctx, tx, actor, n.ID)
	if err != nil {
		return nil, err
	}
	if in.Name != nil || in.Description != nil {
		if el, err = s.eng.Update(ctx, tx, actor, n.ID, engine.UpdateInput{Version: el.Version, Title: in.Name, BodyText: in.Description}); err != nil {
			return nil, err
		}
	}
	if in.ParentID != nil {
		parent := strings.TrimSpace(*in.ParentID)
		if parent != sqlval.Deref(el.ParentID) {
			if parent != "" {
				if err := checkParent(ctx, tx, n.ID, parent); err != nil {
					return nil, err
				}
			}
			if err := archsql.New(tx).MoveElementParent(ctx, archsql.MoveElementParentParams{ID: n.ID, ParentID: optionalNonBlank(parent),
				MemberID: optionalNonBlank(actor.MemberID)}); err != nil {
				return nil, err
			}
			if err := engine.AddActivity(ctx, tx, n.ID, actor.MemberID, "work", "parent", parentChange{optionalNonBlank(parent)}, parentChange{el.ParentID}); err != nil {
				return nil, err
			}
		}
	}
	if err := writeCapability(ctx, tx, n.ID, in); err != nil {
		return nil, err
	}
	if err := s.auditEA(ctx, tx, actor, "capability.update", CapabilityType, n.ID, nil); err != nil {
		return nil, err
	}
	return s.capability(ctx, tx, n.ID)
}

// LinkCapability collega un'applicazione ("supporta") o un asset logico ("realizza") a una
// capability. Il tipo di relazione si sceglie dal tipo dell'elemento.
func (s *Service) LinkCapability(ctx context.Context, tx pgx.Tx, actor engine.Actor, capRef, elementRef string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	c, err := resolveNode(ctx, tx, capRef, []string{CapabilityType})
	if err != nil || c == nil {
		return firstErr(err, engine.ErrNotFound)
	}
	n, err := resolveNode(ctx, tx, elementRef, []string{AppType, AssetType})
	if err != nil {
		return err
	}
	if n == nil {
		return engine.NotFound("element_id", "", "applicazione o asset logico inesistente")
	}
	rel := RelSupports
	if n.TypeKey == AssetType {
		rel = RelRealizes
	}
	_, err = s.createRelation(ctx, tx, actor, RelationInput{Type: rel, Source: n.ID, Target: c.ID}, true)
	return err
}

// UnlinkCapability toglie il legame tra una capability e un'applicazione o un asset logico (sostiene o realizza); serve PermWrite.
func (s *Service) UnlinkCapability(ctx context.Context, tx pgx.Tx, actor engine.Actor, capRef, elementRef string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	c, err := resolveNode(ctx, tx, capRef, []string{CapabilityType})
	if err != nil || c == nil {
		return firstErr(err, engine.ErrNotFound)
	}
	n, err := resolveNode(ctx, tx, elementRef, []string{AppType, AssetType})
	if err != nil || n == nil {
		return firstErr(err, engine.ErrNotFound)
	}
	return unrelate(ctx, tx, actor, []string{RelSupports, RelRealizes}, n.ID, c.ID)
}

func capabilityByCodeOrName(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	n, err := resolveNode(ctx, tx, ref, []string{CapabilityType})
	if err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return "", engine.InvalidParams("validation.architecture.capability_parent", "padre", map[string]any{"detail": ve.Error()}, "%s", ve.Error())
		}
		return "", err
	}
	if n == nil {
		return "", nil
	}
	return n.ID, nil
}
