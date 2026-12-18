package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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

// fromSandbox legge righe della prova (JSON) e torna nel principale.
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
	if it.Change == "removed" {
		_, err := tx.Exec(ctx, "update field_defs set archived = true, updated_at = now() where key = $1", it.Key)
		return err
	}
	var setID *string
	if err := BindTo(ctx, tx, pr.Env.SbxID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, "select option_set_id from field_defs where key = $1", it.Key).Scan(&setID); err != nil {
		return err
	}
	var exists bool
	if err := BindTo(ctx, tx, pr.Env.MainID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, "select exists (select 1 from field_defs where key = $1)", it.Key).Scan(&exists); err != nil {
		return err
	}
	if setID != nil {
		sets, err := pr.fromSandbox(ctx, tx, "option_sets", "id = $1", *setID)
		if err != nil {
			return err
		}
		if err := writeRows(ctx, tx, "option_sets", sets, true); err != nil {
			return err
		}
		// Le opzioni: quelle già presenti (per nome) si aggiornano, le altre si aggiungono.
		opts, err := pr.fromSandbox(ctx, tx, "options", "option_set_id = $1", *setID)
		if err != nil {
			return err
		}
		var rows []map[string]any
		if err := json.Unmarshal([]byte(opts), &rows); err != nil {
			return err
		}
		for _, r := range rows {
			tag, err := tx.Exec(ctx, `update options set color = $3, ordinal = $4, archived = $5, category = $6, labels = $7
				where option_set_id = $1 and name = $2`, r["option_set_id"], r["name"], r["color"], r["ordinal"], r["archived"], r["category"], r["labels"])
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				one, _ := json.Marshal([]map[string]any{r})
				if err := writeRows(ctx, tx, "options", string(one), true); err != nil {
					return err
				}
			}
		}
	}
	if !exists {
		row, err := pr.fromSandbox(ctx, tx, "field_defs", "key = $1", it.Key)
		if err != nil {
			return err
		}
		return writeRows(ctx, tx, "field_defs", row, false)
	}
	d := o.Data
	_, err := tx.Exec(ctx, `update field_defs set name = $2, help = $3, default_value = $4, settings = $5, aliases = $6, archived = $7, updated_at = now() where key = $1`,
		it.Key, d["name"], d["help"], d["default"], d["settings"], d["aliases"], d["archived"])
	return err
}

func (pr *Promoter) typ(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	if it.Change == "removed" {
		_, err := tx.Exec(ctx, "update element_types set archived_at = now(), updated_at = now() where key = $1 and archived_at is null", it.Key)
		return err
	}
	if err := BindTo(ctx, tx, pr.Env.SbxID); err != nil {
		return err
	}
	var typeID string
	if err := tx.QueryRow(ctx, "select id from element_types where key = $1", it.Key).Scan(&typeID); err != nil {
		return err
	}
	if err := BindTo(ctx, tx, pr.Env.MainID); err != nil {
		return err
	}
	var mainID *string
	err := tx.QueryRow(ctx, "select id from element_types where key = $1", it.Key).Scan(&mainID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	d := o.Data
	if mainID == nil {
		if err := pr.insertType(ctx, tx, it, typeID); err != nil {
			return err
		}
		mainID = &typeID
	} else {
		_, err := tx.Exec(ctx, `update element_types set name = $2, plural_name = $3, description = $4, icon = $5, color = $6, portal_enabled = $7,
			labels = coalesce($8, labels), archived_at = case when $9 then coalesce(archived_at, now()) else null end, updated_at = now() where id = $1`,
			*mainID, d["name"], d["plural_name"], d["description"], d["icon"], d["color"], d["portal"], d["labels"], d["archived"])
		if err != nil {
			return err
		}
	}
	if err := pr.typeFields(ctx, tx, it, *mainID, d); err != nil {
		return err
	}
	return pr.typeLocks(ctx, tx, *mainID, d)
}

// typeLocks riallinea i blocchi per fase dei dati del modulo e il modo dei predefiniti: il principale
// diventa come la prova (senza blocchi né modo nella prova valgono i predefiniti del modulo).
func (pr *Promoter) typeLocks(ctx context.Context, tx pgx.Tx, typeID string, d map[string]any) error {
	var who any
	if m := pr.Env.Member[pr.Env.MainID]; m != "" {
		who = m
	}
	if _, err := tx.Exec(ctx, "delete from type_data_locks where type_id = $1", typeID); err != nil {
		return err
	}
	mode, _ := d["lock_mode"].(string)
	if mode == "" {
		// La prova usa i predefiniti del modulo: anche il principale.
		_, err := tx.Exec(ctx, "delete from type_lock_settings where type_id = $1", typeID)
		return err
	}
	locks, _ := d["data_locks"].(map[string]any)
	for key, until := range locks {
		if _, err := tx.Exec(ctx, `insert into type_data_locks (tenant_id, type_id, data_key, editable_until, updated_by)
			values (app_tenant(), $1, $2, $3, $4)`, typeID, key, fmt.Sprint(until), who); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `insert into type_lock_settings (tenant_id, type_id, mode, decided_at, decided_by) values (app_tenant(), $1, $2, now(), $3)
		on conflict (tenant_id, type_id) do update set mode = excluded.mode, decided_at = now(), decided_by = excluded.decided_by`, typeID, mode, who)
	return err
}

// typeFields riallinea i campi del tipo (quelli di base, non gli override per spazio).
func (pr *Promoter) typeFields(ctx context.Context, tx pgx.Tx, it Item, typeID string, d map[string]any) error {
	fields, _ := d["fields"].(map[string]any)
	keep := []string{}
	for fkey, v := range fields {
		f, _ := v.(map[string]any)
		var fieldID string
		if err := tx.QueryRow(ctx, "select id from field_defs where key = $1", fkey).Scan(&fieldID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return depError(it.Kind, it.Key, fkey)
			}
			return err
		}
		keep = append(keep, fieldID)
		tag, err := tx.Exec(ctx, `update type_fields set required = $3, default_value = $4, ordinal = $5, is_private = $6, show_in_list = $7, condition = $8,
			section = $9, visible_when = $10, required_from = $11, editable_until = coalesce($12::text, '') where type_id = $1 and field_id = $2 and space_id is null`,
			typeID, fieldID, f["required"], f["default"], f["ordinal"], f["private"], f["show_in_list"], f["condition"], f["section"], f["visible_when"], f["required_from"], f["editable_until"])
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			if _, err := tx.Exec(ctx, `insert into type_fields (tenant_id, id, type_id, field_id, required, default_value, ordinal, is_private, show_in_list, condition,
				section, visible_when, required_from, editable_until) values (app_tenant(), gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, coalesce($12::text, ''))`,
				typeID, fieldID, f["required"], f["default"], f["ordinal"], f["private"], f["show_in_list"], f["condition"], f["section"], f["visible_when"], f["required_from"], f["editable_until"]); err != nil {
				return err
			}
		}
	}
	_, err := tx.Exec(ctx, "delete from type_fields where type_id = $1 and space_id is null and not (field_id = any($2::uuid[]))", typeID, keep)
	return err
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
	var exists bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from process_definitions where key = $1)", it.Key).Scan(&exists); err != nil {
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
	d := o.Data
	name, desc, when := fmt.Sprint(d["name"]), fmt.Sprint(d["description"]), fmt.Sprint(d["applies_when"])
	prio, _ := d["priority"].(int)
	archived, _ := d["archived"].(bool)
	_, err = pr.Eng.UpdateProcess(ctx, tx, pr.ActorMain, it.Key, engine.ProcessInput{Name: &name, Description: &desc, Priority: &prio, AppliesWhen: &when, Archived: &archived})
	return err
}

func (pr *Promoter) gate(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	if it.Change == "removed" {
		_, err := tx.Exec(ctx, "delete from gate_policies where environment = $1", it.Key)
		return err
	}
	d := o.Data
	tag, err := tx.Exec(ctx, `update gate_policies set mode = $2, rules = $3, override_enabled = $4, override_hours = $5, updated_by = $6, updated_at = now() where environment = $1`,
		it.Key, d["mode"], d["rules"], d["override_enabled"], d["override_hours"], pr.Env.Member[pr.Env.MainID])
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `insert into gate_policies (tenant_id, id, environment, mode, rules, override_enabled, override_hours, updated_by)
		values (app_tenant(), gen_random_uuid(), $1, $2, $3, $4, $5, $6)`,
		it.Key, d["mode"], d["rules"], d["override_enabled"], d["override_hours"], pr.Env.Member[pr.Env.MainID])
	return err
}

func (pr *Promoter) body(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	if it.Change == "removed" {
		_, err := tx.Exec(ctx, "update governance_bodies set archived = true where id = $1", it.Key)
		return err
	}
	d := o.Data
	tag, err := tx.Exec(ctx, `update governance_bodies set name = $2, kind = $3, description = $4, approval_limit_cents = $5, quorum = $6, archived = $7, inline_decision = $8
		where id = $1`, it.Key, d["name"], d["kind"], d["description"], d["approval_limit_cents"], d["quorum"], d["archived"], d["inline_decision"])
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `insert into governance_bodies (tenant_id, id, name, kind, description, approval_limit_cents, quorum, archived, inline_decision)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8)`, it.Key, d["name"], d["kind"], d["description"], d["approval_limit_cents"], d["quorum"], d["archived"], d["inline_decision"])
	return err
}

// catalog pubblica il catalogo come nuova versione (le pubblicate sono immutabili: la vecchia diventa superata).
func (pr *Promoter) catalog(ctx context.Context, tx pgx.Tx, it Item, o *Obj) error {
	d := o.Data
	var next int
	if err := tx.QueryRow(ctx, "select coalesce(max(version), 0) + 1 from requirement_catalogs where key = $1", it.Key).Scan(&next); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "update requirement_catalogs set status = 'superseded' where key = $1 and status = 'published'", it.Key); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into requirement_catalogs (tenant_id, id, key, version, status, name, description, definition, notes, created_by, published_by, published_at)
		values (app_tenant(), gen_random_uuid(), $1, $2, 'published', $3, $4, $5, $6, $7, $7, now())`,
		it.Key, next, d["name"], d["description"], d["definition"], "Promosso dall'ambiente di prova", pr.Env.Member[pr.Env.MainID])
	return err
}

// insertType porta nel principale un tipo nuovo della prova: insieme degli stati e flusso di lavoro
// prima, poi il tipo e la sua presenza negli spazi che esistono anche nel principale.
func (pr *Promoter) insertType(ctx context.Context, tx pgx.Tx, it Item, typeID string) error {
	row, err := pr.fromSandbox(ctx, tx, "element_types", "id = $1", typeID)
	if err != nil {
		return err
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(row), &rows); err != nil || len(rows) != 1 {
		return fmt.Errorf("tipo %s non leggibile", it.Key)
	}
	if set, ok := rows[0]["state_set_id"].(string); ok {
		sets, err := pr.fromSandbox(ctx, tx, "option_sets", "id = $1", set)
		if err != nil {
			return err
		}
		if err := writeRows(ctx, tx, "option_sets", sets, true); err != nil {
			return err
		}
		opts, err := pr.fromSandbox(ctx, tx, "options", "option_set_id = $1", set)
		if err != nil {
			return err
		}
		if err := writeRows(ctx, tx, "options", opts, true); err != nil {
			return err
		}
	}
	if wf, ok := rows[0]["workflow_id"].(string); ok {
		w, err := pr.fromSandbox(ctx, tx, "workflows", "id = $1", wf)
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
	var sts []map[string]any
	_ = json.Unmarshal([]byte(st), &sts)
	for _, r := range sts {
		var ok bool
		if err := tx.QueryRow(ctx, "select exists (select 1 from spaces where id = $1)", r["space_id"]).Scan(&ok); err != nil {
			return err
		}
		if ok {
			one, _ := json.Marshal([]map[string]any{r})
			if err := writeRows(ctx, tx, "space_types", string(one), true); err != nil {
				return err
			}
		}
	}
	return nil
}
