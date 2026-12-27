package lifecycle

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/fields"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Create crea un elemento pubblicato (con numero) nello stato iniziale del workflow.
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor core.Actor, in element.CreateInput) (*core.Element, error) {
	var err error
	if in.Title, err = element.CheckNewTitle(in.Title); err != nil {
		return nil, err
	}
	t, err := core.LoadType(ctx, tx, in.TypeKey)
	if err != nil {
		return nil, err
	}
	q := elementsql.New(tx)
	archived, err := q.IsElementTypeArchived(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	if archived {
		return nil, core.Invalid("type", "il tipo %s è archiviato: non si possono creare elementi nuovi", t.Name)
	}
	// Numerazione: lock di riga sullo spazio, il numero non si ripete mai. Prima il lock dell'audit
	// (lo stesso ordine di chi ha già scritto un evento nella transazione): senza, due creazioni
	// concorrenti possono andare in deadlock (una tiene la riga e aspetta l'audit, l'altra il contrario).
	if err := audit.LockChain(ctx, tx); err != nil {
		return nil, err
	}
	// La chiave la assegna il database (elements.ref); un tipo standard riceve qui il suo prefisso
	// se non l'ha ancora (keys.go).
	if err := core.EnsureTypeRefPrefix(ctx, tx, t); err != nil {
		return nil, err
	}
	spaceID, number, err := element.NextElementNumber(ctx, q, in.SpaceKey, t)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.NotFound("space", "space", "spazio inesistente o tipo non ammesso nello spazio")
	}
	if err != nil {
		return nil, err
	}
	stateID, err := element.InitialStateID(t)
	if err != nil {
		return nil, err
	}
	defs, err := fields.LoadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return nil, err
	}
	values, rows, err := fields.Normalize(ctx, tx, defs, nil, in.Fields, false)
	if err != nil {
		return nil, err
	}
	if in.UnitID != "" {
		if unit, err := element.OwnerUnit(ctx, tx, in.UnitID); err != nil {
			return nil, err
		} else if unit == "" {
			return nil, core.InvalidCode("validation.org_unit_not_found", "unit_id", "unità organizzativa inesistente")
		}
	}
	id := db.NewID()
	fieldsJSON, err := element.JsonObject(values)
	if err != nil {
		return nil, err
	}
	err = q.InsertElement(ctx, elementsql.InsertElementParams{ID: id, SpaceID: spaceID, TypeID: t.ID, Number: number, Title: in.Title,
		BodyText: in.BodyText, StateID: stateID, AssigneeID: sqlval.OptionalString(in.AssigneeID), MemberID: sqlval.OptionalString(actor.MemberID),
		ParentID: sqlval.OptionalString(in.ParentID), UnitID: sqlval.OptionalString(in.UnitID), Fields: fieldsJSON})
	if err != nil {
		return nil, err
	}
	if err := fields.SyncValues(ctx, tx, id, defs, rows); err != nil {
		return nil, err
	}
	if err := config.AddActivity(ctx, tx, id, actor.MemberID, "created", "", map[string]any{"type": t.Key, "state": t.Workflow.Initial}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{
		Action: "element.create", EntityType: t.Key, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: element.WithRuleAudit(ctx, map[string]any{"space": in.SpaceKey, "number": number}),
	}); err != nil {
		return nil, err
	}
	reader := config.ReadBack(actor)
	if actor.MemberID == "" {
		reader = automation.SystemReader // creato da un'automazione a tempo: nessun membro
	}
	el, err := s.Get(ctx, tx, reader, id)
	if err != nil || in.DeferStart {
		return el, err
	}
	return s.StartProcess(ctx, tx, actor, el)
}
