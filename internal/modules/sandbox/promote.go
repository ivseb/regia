package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/sandbox/internal/sandboxsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Applicazione nel principale
// ---------------------------------------------------------------------

// Promoter porta gli oggetti scelti dalla prova nel principale, dentro la transazione del chiamante.
type Promoter struct {
	Eng       *engine.Service
	Env       *Env
	Sbx       Snap
	Remap     Remapper // prova → principale (tenant e persona)
	ActorMain engine.Actor
	ActorSbx  engine.Actor
}

func depError(kind, key, needs string) error {
	return engine.InvalidCode("validation.sandbox.dependency", "items", "«%s» (%s) richiede «%s», che nel principale non c'è: promuovi anche quello", key, kind, needs)
}

// Apply porta nel principale un oggetto scelto; lascia la transazione legata al principale.
func (pr *Promoter) Apply(ctx context.Context, tx pgx.Tx, it Item) error {
	o := pr.Sbx[SnapKey(it.Kind, it.Key)]
	if err := BindTo(ctx, tx, pr.Env.MainID); err != nil {
		return err
	}
	switch it.Kind {
	case kindField:
		return pr.field(ctx, tx, it, o)
	case kindType:
		return pr.typ(ctx, tx, it, o)
	case kindProcess:
		return pr.process(ctx, tx, it, o)
	case kindGate:
		return pr.gate(ctx, tx, it, o)
	case kindBody:
		return pr.body(ctx, tx, it, o)
	case kindCatalog:
		return pr.catalog(ctx, tx, it, o)
	}
	return engine.InvalidCode("validation.sandbox.item_unknown", "items", "oggetto sconosciuto: %s", it.Kind)
}

// fromSandbox legge righe della prova (JSON) e torna nel principale. La tabella e il filtro si scelgono
// a runtime (opzioni, tipi, spazi…): l'istruzione resta testuale.
func (pr *Promoter) fromSandbox(ctx context.Context, tx pgx.Tx, table, where string, args ...any) (string, error) {
	if err := BindTo(ctx, tx, pr.Env.SbxID); err != nil {
		return "", err
	}
	var raw []byte
	err := tx.QueryRow(ctx, fmt.Sprintf("select coalesce(jsonb_agg(to_jsonb(t)), '[]'::jsonb) from %s t where %s", table, where), args...).Scan(&raw)
	if err != nil {
		return "", err
	}
	if err := BindTo(ctx, tx, pr.Env.MainID); err != nil {
		return "", err
	}
	return pr.Remap.apply(string(raw)), nil
}

func (pr *Promoter) field(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	q := sandboxsql.New(tx)
	if it.Change == "removed" {
		return q.ArchiveFieldByKey(ctx, it.Key)
	}
	if err := BindTo(ctx, tx, pr.Env.SbxID); err != nil {
		return err
	}
	setID, err := q.GetFieldOptionSetID(ctx, it.Key)
	if err != nil {
		return err
	}
	if err := BindTo(ctx, tx, pr.Env.MainID); err != nil {
		return err
	}
	exists, err := q.FieldKeyExists(ctx, it.Key)
	if err != nil {
		return err
	}
	if setID != nil {
		if err := pr.copyOptions(ctx, tx, q, *setID); err != nil {
			return err
		}
	}
	if !exists {
		row, err := pr.fromSandbox(ctx, tx, "field_defs", "key = $1", it.Key)
		if err != nil {
			return err
		}
		return writeRows(ctx, tx, "field_defs", row, false)
	}
	d, err := dataOf[fieldData](o)
	if err != nil {
		return err
	}
	return q.UpdateFieldDef(ctx, sandboxsql.UpdateFieldDefParams{Key: it.Key, Name: d.Name, Help: d.Help, DefaultValue: sqlJSON(d.Default),
		Settings: sqlJSON(d.Settings), Aliases: d.Aliases, Archived: d.Archived})
}

// copyOptions porta nel principale l'insieme di valori e le sue opzioni: quelle già presenti (per nome)
// si aggiornano, le altre si aggiungono.
func (pr *Promoter) copyOptions(ctx context.Context, tx pgx.Tx, q *sandboxsql.Queries, setID string) error {
	sets, err := pr.fromSandbox(ctx, tx, "option_sets", "id = $1", setID)
	if err != nil {
		return err
	}
	if err := writeRows(ctx, tx, "option_sets", sets, true); err != nil {
		return err
	}
	opts, err := pr.fromSandbox(ctx, tx, "options", "option_set_id = $1", setID)
	if err != nil {
		return err
	}
	// Le righe intere restano JSON grezzo: la tabella si copia colonna per colonna senza interpretarla.
	var rows []json.RawMessage
	if err := json.Unmarshal([]byte(opts), &rows); err != nil {
		return err
	}
	for _, raw := range rows {
		var r optionRow
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		n, err := q.UpdateOptionByName(ctx, sandboxsql.UpdateOptionByNameParams{OptionSetID: setID, Name: r.Name, Color: r.Color, Ordinal: r.Ordinal,
			Archived: r.Archived, Category: r.Category, Labels: sqlJSON(r.Labels)})
		if err != nil {
			return err
		}
		if n == 0 {
			if err := writeRows(ctx, tx, "options", "["+string(raw)+"]", true); err != nil {
				return err
			}
		}
	}
	return nil
}

func (pr *Promoter) typ(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	q := sandboxsql.New(tx)
	if it.Change == "removed" {
		return q.ArchiveTypeByKey(ctx, it.Key)
	}
	if err := BindTo(ctx, tx, pr.Env.SbxID); err != nil {
		return err
	}
	typeID, err := q.GetElementTypeID(ctx, it.Key)
	if err != nil {
		return err
	}
	if err := BindTo(ctx, tx, pr.Env.MainID); err != nil {
		return err
	}
	mainID, err := q.GetElementTypeID(ctx, it.Key)
	isNew := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !isNew {
		return err
	}
	d, err := dataOf[typeData](o)
	if err != nil {
		return err
	}
	if isNew {
		if err := pr.insertType(ctx, tx, it, typeID); err != nil {
			return err
		}
		mainID = typeID
	} else if err := q.UpdateElementType(ctx, sandboxsql.UpdateElementTypeParams{ID: mainID, Name: d.Name, PluralName: d.PluralName,
		Description: d.Description, Icon: d.Icon, Color: d.Color, PortalEnabled: d.Portal, Labels: sqlJSON(d.Labels), Archived: d.Archived}); err != nil {
		return err
	}
	if err := pr.typeFields(ctx, q, it, mainID, d.Fields); err != nil {
		return err
	}
	return pr.typeLocks(ctx, q, mainID, d)
}

// typeLocks riallinea i blocchi per fase dei dati del modulo e il modo dei predefiniti: il principale
// diventa come la prova (senza blocchi né modo nella prova valgono i predefiniti del modulo).
func (pr *Promoter) typeLocks(ctx context.Context, q *sandboxsql.Queries, typeID string, d typeData) error {
	who := sqlval.OptionalString(pr.Env.Member[pr.Env.MainID])
	if err := q.DeleteTypeLockCorrections(ctx, typeID); err != nil {
		return err
	}
	for key, roles := range d.Corrections {
		if err := q.InsertTypeLockCorrection(ctx, sandboxsql.InsertTypeLockCorrectionParams{TypeID: typeID, DataKey: key,
			Roles: strings.Split(roles, ","), UpdatedBy: who}); err != nil {
			return err
		}
	}
	if err := q.DeleteTypeDataLocks(ctx, typeID); err != nil {
		return err
	}
	if d.LockMode == "" {
		// La prova usa i predefiniti del modulo: anche il principale.
		return q.DeleteTypeLockSettings(ctx, typeID)
	}
	for key, until := range d.DataLocks {
		if err := q.InsertTypeDataLock(ctx, sandboxsql.InsertTypeDataLockParams{TypeID: typeID, DataKey: key, EditableUntil: until, UpdatedBy: who}); err != nil {
			return err
		}
	}
	return q.UpsertTypeLockSettings(ctx, sandboxsql.UpsertTypeLockSettingsParams{TypeID: typeID, Mode: d.LockMode, DecidedBy: who})
}

// typeFields riallinea i campi del tipo (quelli di base, non gli override per spazio).
func (pr *Promoter) typeFields(ctx context.Context, q *sandboxsql.Queries, it Item, typeID string, fields map[string]typeFieldData) error {
	keep := []string{}
	for fkey, f := range fields {
		fieldID, err := q.GetFieldIDByKey(ctx, fkey)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return depError(it.Kind, it.Key, fkey)
			}
			return err
		}
		keep = append(keep, fieldID)
		n, err := q.UpdateTypeField(ctx, sandboxsql.UpdateTypeFieldParams{TypeID: typeID, FieldID: fieldID, Required: f.Required, DefaultValue: sqlJSON(f.Default),
			Ordinal: f.Ordinal, IsPrivate: f.Private, ShowInList: f.ShowInList, Condition: sqlJSON(f.Condition), Section: f.Section,
			VisibleWhen: f.VisibleWhen, RequiredFrom: f.RequiredFrom, EditableUntil: f.EditableUntil})
		if err != nil {
			return err
		}
		if n == 0 {
			if err := q.InsertTypeField(ctx, sandboxsql.InsertTypeFieldParams{TypeID: typeID, FieldID: fieldID, Required: f.Required, DefaultValue: sqlJSON(f.Default),
				Ordinal: f.Ordinal, IsPrivate: f.Private, ShowInList: f.ShowInList, Condition: sqlJSON(f.Condition), Section: f.Section,
				VisibleWhen: f.VisibleWhen, RequiredFrom: f.RequiredFrom, EditableUntil: f.EditableUntil}); err != nil {
				return err
			}
		}
	}
	return q.DeleteTypeFieldsExcept(ctx, sandboxsql.DeleteTypeFieldsExceptParams{TypeID: typeID, Keep: keep})
}

func (pr *Promoter) process(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	if it.Change == "removed" {
		archived := true
		_, err := pr.Eng.UpdateProcess(ctx, tx, pr.ActorMain, it.Key, engine.ProcessInput{Archived: &archived})
		return err
	}
	if err := BindTo(ctx, tx, pr.Env.SbxID); err != nil {
		return err
	}
	b, err := pr.Eng.Export(ctx, tx, pr.ActorSbx, it.Key, 0)
	if err != nil {
		return err
	}
	if err := BindTo(ctx, tx, pr.Env.MainID); err != nil {
		return err
	}
	exists, err := sandboxsql.New(tx).ProcessExists(ctx, it.Key)
	if err != nil {
		return err
	}
	b.Notes = "Promosso dall'ambiente di prova"
	if exists && it.BeforeDef == nil {
		// Stessa definizione: cambiano solo i dati del processo, niente nuova versione.
	} else if _, _, err := pr.Eng.Import(ctx, tx, pr.ActorMain, b, true); err != nil {
		return err
	}
	if !exists {
		return nil
	}
	d, err := dataOf[processData](o)
	if err != nil {
		return err
	}
	_, err = pr.Eng.UpdateProcess(ctx, tx, pr.ActorMain, it.Key, engine.ProcessInput{Name: &d.Name, Description: &d.Description, Priority: &d.Priority,
		AppliesWhen: &d.AppliesWhen, Archived: &d.Archived})
	return err
}

func (pr *Promoter) gate(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	q := sandboxsql.New(tx)
	if it.Change == "removed" {
		return q.DeleteGatePolicy(ctx, it.Key)
	}
	d, err := dataOf[gateData](o)
	if err != nil {
		return err
	}
	who := pr.Env.Member[pr.Env.MainID]
	n, err := q.UpdateGatePolicy(ctx, sandboxsql.UpdateGatePolicyParams{Environment: it.Key, Mode: d.Mode, Rules: sqlJSON(d.Rules),
		OverrideEnabled: d.OverrideEnabled, OverrideHours: d.OverrideHours, UpdatedBy: who})
	if err != nil || n > 0 {
		return err
	}
	return q.InsertGatePolicy(ctx, sandboxsql.InsertGatePolicyParams{Environment: it.Key, Mode: d.Mode, Rules: sqlJSON(d.Rules),
		OverrideEnabled: d.OverrideEnabled, OverrideHours: d.OverrideHours, UpdatedBy: who})
}

func (pr *Promoter) body(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	q := sandboxsql.New(tx)
	if it.Change == "removed" {
		return q.ArchiveBody(ctx, it.Key)
	}
	d, err := dataOf[bodyData](o)
	if err != nil {
		return err
	}
	n, err := q.UpdateBody(ctx, sandboxsql.UpdateBodyParams{ID: it.Key, Name: d.Name, Kind: d.Kind, Description: d.Description,
		ApprovalLimitCents: d.ApprovalLimitCents, Quorum: d.Quorum, Archived: d.Archived, InlineDecision: d.InlineDecision})
	if err != nil || n > 0 {
		return err
	}
	return q.InsertBody(ctx, sandboxsql.InsertBodyParams{ID: it.Key, Name: d.Name, Kind: d.Kind, Description: d.Description,
		ApprovalLimitCents: d.ApprovalLimitCents, Quorum: d.Quorum, Archived: d.Archived, InlineDecision: d.InlineDecision})
}

// catalog pubblica il catalogo come nuova versione (le pubblicate sono immutabili: la vecchia diventa superata).
func (pr *Promoter) catalog(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	d, err := dataOf[catalogData](o)
	if err != nil {
		return err
	}
	q := sandboxsql.New(tx)
	next, err := q.NextCatalogVersion(ctx, it.Key)
	if err != nil {
		return err
	}
	if err := q.SupersedeCatalog(ctx, it.Key); err != nil {
		return err
	}
	return q.InsertCatalog(ctx, sandboxsql.InsertCatalogParams{Key: it.Key, Version: next, Name: d.Name, Description: d.Description,
		Definition: sqlJSON(d.Definition), Notes: "Promosso dall'ambiente di prova", MemberID: pr.Env.Member[pr.Env.MainID]})
}

// insertType porta nel principale un tipo nuovo della prova: insieme degli stati e flusso di lavoro
// prima, poi il tipo e la sua presenza negli spazi che esistono anche nel principale.
func (pr *Promoter) insertType(ctx context.Context, tx pgx.Tx, it Item, typeID string) error {
	row, err := pr.fromSandbox(ctx, tx, "element_types", "id = $1", typeID)
	if err != nil {
		return err
	}
	var rows []struct {
		StateSetID *string `json:"state_set_id"`
		WorkflowID *string `json:"workflow_id"`
	}
	if err := json.Unmarshal([]byte(row), &rows); err != nil || len(rows) != 1 {
		return fmt.Errorf("tipo %s non leggibile", it.Key)
	}
	if set := rows[0].StateSetID; set != nil {
		sets, err := pr.fromSandbox(ctx, tx, "option_sets", "id = $1", *set)
		if err != nil {
			return err
		}
		if err := writeRows(ctx, tx, "option_sets", sets, true); err != nil {
			return err
		}
		opts, err := pr.fromSandbox(ctx, tx, "options", "option_set_id = $1", *set)
		if err != nil {
			return err
		}
		if err := writeRows(ctx, tx, "options", opts, true); err != nil {
			return err
		}
	}
	if wf := rows[0].WorkflowID; wf != nil {
		w, err := pr.fromSandbox(ctx, tx, "workflows", "id = $1", *wf)
		if err != nil {
			return err
		}
		if err := writeRows(ctx, tx, "workflows", w, true); err != nil {
			return err
		}
	}
	if err := writeRows(ctx, tx, "element_types", row, false); err != nil {
		return err
	}
	st, err := pr.fromSandbox(ctx, tx, "space_types", "type_id = $1", typeID)
	if err != nil {
		return err
	}
	// Righe intere di space_types, copiate senza interpretarle: restano JSON grezzo.
	var sts []json.RawMessage
	_ = json.Unmarshal([]byte(st), &sts)
	q := sandboxsql.New(tx)
	for _, raw := range sts {
		var r struct {
			SpaceID string `json:"space_id"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		ok, err := q.SpaceExists(ctx, r.SpaceID)
		if err != nil {
			return err
		}
		if ok {
			if err := writeRows(ctx, tx, "space_types", "["+string(raw)+"]", true); err != nil {
				return err
			}
		}
	}
	return nil
}
