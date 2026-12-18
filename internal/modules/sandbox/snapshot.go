// Package sandbox gestisce l'ambiente di prova: la copia della configurazione tra principale e prova,
// il confronto per oggetto e la promozione nel principale.
package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Confronto e promozione della configurazione tra la prova e il principale (migrazione 0065).
//
// Si confrontano oggetti di sei tipi: campi (con le opzioni), tipi (con i campi del tipo), processi
// (versione pubblicata), gate di rilascio, organi di governo e cataloghi di requisiti. Ciò che si
// propone di promuovere è ciò che la prova ha cambiato rispetto alla copia di partenza (baseline,
// un'impronta per oggetto salvata alla creazione); se nel frattempo anche il principale è cambiato
// l'oggetto è segnato «conflitto» e non è preselezionato.

const (
	kindField   = "field"
	kindType    = "type"
	kindProcess = "process"
	kindGate    = "gate"
	kindBody    = "body"
	kindCatalog = "catalog"
)

// Kinds nell'ordine in cui si promuove: i campi prima dei tipi che li usano, i tipi prima dei processi.
var Kinds = []string{kindField, kindType, kindProcess, kindGate, kindBody, kindCatalog}

// Obj è un oggetto di configurazione, in una forma confrontabile.
type Obj struct {
	Kind, Key, Name string
	Data            map[string]any
	Def             *engine.Workflow
	Hash            string
}

type Snap map[string]*Obj

func SnapKey(kind, key string) string { return kind + "/" + key }

func (o *Obj) seal() {
	raw, _ := json.Marshal(o.Data)
	sum := sha256.Sum256(raw)
	o.Hash = hex.EncodeToString(sum[:8])
}

func (m Snap) add(o *Obj) {
	o.seal()
	m[SnapKey(o.Kind, o.Key)] = o
}

// Snapshot legge la configurazione del tenant corrente della transazione.
func Snapshot(ctx context.Context, tx pgx.Tx) (Snap, error) {
	out := Snap{}
	if err := snapFields(ctx, tx, out); err != nil {
		return nil, fmt.Errorf("campi: %w", err)
	}
	if err := snapTypes(ctx, tx, out); err != nil {
		return nil, fmt.Errorf("tipi: %w", err)
	}
	if err := snapProcesses(ctx, tx, out); err != nil {
		return nil, fmt.Errorf("processi: %w", err)
	}
	if err := snapMisc(ctx, tx, out); err != nil {
		return nil, fmt.Errorf("gate, organi e cataloghi: %w", err)
	}
	return out, nil
}

func snapFields(ctx context.Context, tx pgx.Tx, out Snap) error {
	opts := map[string]map[string]any{}
	rows, err := tx.Query(ctx, `select option_set_id, name, color, ordinal, archived, category, labels from options`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var set, name string
		var color, category *string
		var ord int
		var archived bool
		var labels any
		if err := rows.Scan(&set, &name, &color, &ord, &archived, &category, &labels); err != nil {
			rows.Close()
			return err
		}
		if opts[set] == nil {
			opts[set] = map[string]any{}
		}
		opts[set][name] = map[string]any{"color": color, "ordinal": ord, "archived": archived, "category": category, "labels": labels}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	fr, err := tx.Query(ctx, `select key, name, data_type, is_multi, settings, aliases, help, default_value, archived, option_set_id from field_defs order by key`)
	if err != nil {
		return err
	}
	defer fr.Close()
	for fr.Next() {
		var key, name, dt, help string
		var multi, archived bool
		var settings, def any
		var aliases []string
		var set *string
		if err := fr.Scan(&key, &name, &dt, &multi, &settings, &aliases, &help, &def, &archived, &set); err != nil {
			return err
		}
		d := map[string]any{"name": name, "data_type": dt, "multi": multi, "settings": settings, "aliases": aliases, "help": help, "default": def, "archived": archived}
		if set != nil {
			d["options"] = opts[*set]
		}
		out.add(&Obj{Kind: kindField, Key: key, Name: name, Data: d})
	}
	return fr.Err()
}

func snapTypes(ctx context.Context, tx pgx.Tx, out Snap) error {
	tf := map[string]map[string]any{}
	rows, err := tx.Query(ctx, `select tf.type_id, f.key, tf.required, tf.default_value, tf.ordinal, tf.is_private, tf.show_in_list, tf.condition,
		tf.section, tf.visible_when, tf.required_from, tf.editable_until from type_fields tf join field_defs f on f.id = tf.field_id where tf.space_id is null`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var typ, key, section, vis, reqFrom, until string
		var required, private, show bool
		var def, cond any
		var ord int
		if err := rows.Scan(&typ, &key, &required, &def, &ord, &private, &show, &cond, &section, &vis, &reqFrom, &until); err != nil {
			rows.Close()
			return err
		}
		if tf[typ] == nil {
			tf[typ] = map[string]any{}
		}
		tf[typ][key] = map[string]any{"required": required, "default": def, "ordinal": ord, "private": private, "show_in_list": show,
			"condition": cond, "section": section, "visible_when": vis, "required_from": reqFrom, "editable_until": until}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	locks, modes, err := snapTypeLocks(ctx, tx)
	if err != nil {
		return err
	}
	tr, err := tx.Query(ctx, `select id, key, name, plural_name, description, icon, color, portal_enabled, archived_at is not null, labels from element_types order by key`)
	if err != nil {
		return err
	}
	defer tr.Close()
	for tr.Next() {
		var id, key, name, desc string
		var plural, icon, color *string
		var portal, archived bool
		var labels any
		if err := tr.Scan(&id, &key, &name, &plural, &desc, &icon, &color, &portal, &archived, &labels); err != nil {
			return err
		}
		d := map[string]any{"name": name, "plural_name": plural, "description": desc, "icon": icon, "color": color, "portal": portal,
			"archived": archived, "labels": labels, "fields": tf[id]}
		// Blocchi per fase dei dati del modulo (migrazione 0181), quelli in vigore: senza il modo valgono i
		// predefiniti del modulo. Solo se il tipo ne ha, così l'impronta dei tipi che non li usano resta
		// quella di prima.
		m, configured := modes[id]
		l := locks[id]
		if !configured {
			l = defaultLocks(key)
		} else {
			d["lock_mode"] = m
		}
		if len(l) > 0 || configured {
			if l == nil {
				l = map[string]any{}
			}
			d["data_locks"] = l
		}
		out.add(&Obj{Kind: kindType, Key: key, Name: name, Data: d})
	}
	return tr.Err()
}

// defaultLocks: i blocchi consigliati dal modulo per il tipo (quelli che valgono senza configurazione).
func defaultLocks(typeKey string) map[string]any {
	var out map[string]any
	for _, d := range engine.LockableOf(typeKey) {
		if d.Default != "" {
			if out == nil {
				out = map[string]any{}
			}
			out[d.Key] = d.Default
		}
	}
	return out
}

// snapTypeLocks legge i blocchi per fase dei dati dei moduli (type_data_locks: dato → fase fino a cui si
// modifica) e il modo dei predefiniti (type_lock_settings), per id del tipo.
func snapTypeLocks(ctx context.Context, tx pgx.Tx) (map[string]map[string]any, map[string]string, error) {
	locks := map[string]map[string]any{}
	rows, err := tx.Query(ctx, `select type_id, data_key, editable_until from type_data_locks`)
	if err != nil {
		return nil, nil, err
	}
	var typ, key, until string
	if _, err := pgx.ForEachRow(rows, []any{&typ, &key, &until}, func() error {
		if locks[typ] == nil {
			locks[typ] = map[string]any{}
		}
		locks[typ][key] = until
		return nil
	}); err != nil {
		return nil, nil, err
	}
	modes := map[string]string{}
	rows, err = tx.Query(ctx, `select type_id, mode from type_lock_settings`)
	if err != nil {
		return nil, nil, err
	}
	var mode string
	if _, err := pgx.ForEachRow(rows, []any{&typ, &mode}, func() error {
		modes[typ] = mode
		return nil
	}); err != nil {
		return nil, nil, err
	}
	return locks, modes, nil
}

func snapProcesses(ctx context.Context, tx pgx.Tx, out Snap) error {
	rows, err := tx.Query(ctx, `select d.key, d.name, d.description, t.key, d.priority, d.applies_when, d.archived, v.definition
		from process_definitions d join element_types t on t.id = d.type_id
		join process_versions v on v.process_id = d.id and v.status = 'published' order by d.key`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key, name, desc, typ, when string
		var prio int
		var archived bool
		var raw []byte
		if err := rows.Scan(&key, &name, &desc, &typ, &prio, &when, &archived, &raw); err != nil {
			return err
		}
		w, err := engine.DecodeDefinition(raw)
		if err != nil {
			return fmt.Errorf("processo %s: %w", key, err)
		}
		norm, _ := json.Marshal(w)
		var def any
		_ = json.Unmarshal(norm, &def)
		out.add(&Obj{Kind: kindProcess, Key: key, Name: name, Def: w, Data: map[string]any{"name": name, "description": desc, "type": typ,
			"priority": prio, "applies_when": when, "archived": archived, "definition": def}})
	}
	return rows.Err()
}

func snapMisc(ctx context.Context, tx pgx.Tx, out Snap) error {
	g, err := tx.Query(ctx, `select environment, mode, rules, override_enabled, override_hours from gate_policies order by environment`)
	if err != nil {
		return err
	}
	for g.Next() {
		var env, mode string
		var rules any
		var en bool
		var hours int
		if err := g.Scan(&env, &mode, &rules, &en, &hours); err != nil {
			g.Close()
			return err
		}
		out.add(&Obj{Kind: kindGate, Key: env, Name: env, Data: map[string]any{"mode": mode, "rules": rules, "override_enabled": en, "override_hours": hours}})
	}
	g.Close()
	if err := g.Err(); err != nil {
		return err
	}
	b, err := tx.Query(ctx, `select id, name, kind, description, approval_limit_cents, quorum, archived, inline_decision from governance_bodies order by name`)
	if err != nil {
		return err
	}
	for b.Next() {
		var id, name, kind, desc string
		var limit *int64
		var quorum *int16
		var archived, inline bool
		if err := b.Scan(&id, &name, &kind, &desc, &limit, &quorum, &archived, &inline); err != nil {
			b.Close()
			return err
		}
		out.add(&Obj{Kind: kindBody, Key: id, Name: name, Data: map[string]any{"name": name, "kind": kind, "description": desc,
			"approval_limit_cents": limit, "quorum": quorum, "archived": archived, "inline_decision": inline}})
	}
	b.Close()
	if err := b.Err(); err != nil {
		return err
	}
	c, err := tx.Query(ctx, `select key, name, description, definition from requirement_catalogs where status = 'published' order by key`)
	if err != nil {
		return err
	}
	defer c.Close()
	for c.Next() {
		var key, name, desc string
		var def any
		if err := c.Scan(&key, &name, &desc, &def); err != nil {
			return err
		}
		out.add(&Obj{Kind: kindCatalog, Key: key, Name: name, Data: map[string]any{"name": name, "description": desc, "definition": def}})
	}
	return c.Err()
}
