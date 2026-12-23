// Package sandbox gestisce l'ambiente di prova: la copia della configurazione tra principale e prova,
// il confronto per oggetto e la promozione nel principale.
package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/sandbox/internal/sandboxsql"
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

// Snap è la fotografia della configurazione di un'organizzazione, per confrontare principale e prova: oggetti
// per chiave (vedi SnapKey).
type Snap map[string]*Obj

// SnapKey è la chiave di un oggetto in Snap: tipo e chiave separati da una barra.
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

// decodeJSON legge una colonna jsonb nel valore generico che entra nell'impronta: le chiavi delle
// mappe si ordinano nella codifica, quindi l'impronta non dipende dall'ordine di PostgreSQL.
func decodeJSON(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

// I dati di ogni oggetto sono mappe generiche perché il confronto li tratta per attributo e l'impronta
// (baseline salvata nel database) è calcolata sul JSON con le chiavi ordinate: una struct la cambierebbe.
func snapFields(ctx context.Context, tx pgx.Tx, out Snap) error {
	q := sandboxsql.New(tx)
	opts := map[string]map[string]any{}
	options, err := q.ListSnapOptions(ctx)
	if err != nil {
		return err
	}
	for _, o := range options {
		if opts[o.OptionSetID] == nil {
			opts[o.OptionSetID] = map[string]any{}
		}
		opts[o.OptionSetID][o.Name] = map[string]any{"color": o.Color, "ordinal": int(o.Ordinal), "archived": o.Archived, "category": o.Category, "labels": decodeJSON(o.Labels)}
	}
	fields, err := q.ListSnapFields(ctx)
	if err != nil {
		return err
	}
	for _, f := range fields {
		d := map[string]any{"name": f.Name, "data_type": f.DataType, "multi": f.IsMulti, "settings": decodeJSON(f.Settings), "aliases": f.Aliases,
			"help": f.Help, "default": decodeJSON(f.DefaultValue), "archived": f.Archived}
		if f.OptionSetID != nil {
			d["options"] = opts[*f.OptionSetID]
		}
		out.add(&Obj{Kind: kindField, Key: f.Key, Name: f.Name, Data: d})
	}
	return nil
}

func snapTypes(ctx context.Context, tx pgx.Tx, out Snap) error {
	q := sandboxsql.New(tx)
	tf := map[string]map[string]any{}
	typeFields, err := q.ListSnapTypeFields(ctx)
	if err != nil {
		return err
	}
	for _, f := range typeFields {
		if tf[f.TypeID] == nil {
			tf[f.TypeID] = map[string]any{}
		}
		tf[f.TypeID][f.Key] = map[string]any{"required": f.Required, "default": decodeJSON(f.DefaultValue), "ordinal": int(f.Ordinal), "private": f.IsPrivate,
			"show_in_list": f.ShowInList, "condition": decodeJSON(f.Condition), "section": f.Section, "visible_when": f.VisibleWhen,
			"required_from": f.RequiredFrom, "editable_until": f.EditableUntil}
	}
	locks, modes, err := snapTypeLocks(ctx, q)
	if err != nil {
		return err
	}
	corrections, err := snapLockCorrections(ctx, q)
	if err != nil {
		return err
	}
	types, err := q.ListSnapTypes(ctx)
	if err != nil {
		return err
	}
	for _, t := range types {
		d := map[string]any{"name": t.Name, "plural_name": t.PluralName, "description": t.Description, "icon": t.Icon, "color": t.Color, "portal": t.PortalEnabled,
			"archived": t.Archived, "labels": decodeJSON(t.Labels), "fields": tf[t.ID]}
		// Blocchi per fase dei dati del modulo, quelli in vigore: senza il modo valgono i
		// predefiniti del modulo. Solo se il tipo ne ha, così l'impronta dei tipi che non li usano resta
		// quella di prima.
		m, configured := modes[t.ID]
		l := locks[t.ID]
		if !configured {
			l = defaultLocks(t.Key)
		} else {
			d["lock_mode"] = m
		}
		if len(l) > 0 || configured {
			if l == nil {
				l = map[string]any{}
			}
			d["data_locks"] = l
		}
		if c := corrections[t.ID]; len(c) > 0 {
			d["lock_corrections"] = c
		}
		out.add(&Obj{Kind: kindType, Key: t.Key, Name: t.Name, Data: d})
	}
	return nil
}

// snapLockCorrections: per tipo, i ruoli che correggono sul posto ogni dato bloccato.
func snapLockCorrections(ctx context.Context, q *sandboxsql.Queries) (byType, error) {
	rows, err := q.ListTypeLockCorrections(ctx)
	if err != nil {
		return nil, err
	}
	out := byType{}
	for _, r := range rows {
		out.put(r.TypeID, r.DataKey, strings.Join(r.Roles, ","))
	}
	return out, nil
}

// byType tiene, per tipo, un valore per ogni dato: è la forma che il confronto legge riga per riga.
type byType map[string]map[string]any

func (m byType) put(typeID, key string, v any) {
	if m[typeID] == nil {
		m[typeID] = map[string]any{}
	}
	m[typeID][key] = v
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
func snapTypeLocks(ctx context.Context, q *sandboxsql.Queries) (byType, map[string]string, error) {
	locks := byType{}
	rows, err := q.ListTypeDataLocks(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		locks.put(r.TypeID, r.DataKey, r.EditableUntil)
	}
	modes := map[string]string{}
	settings, err := q.ListTypeLockModes(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range settings {
		modes[r.TypeID] = r.Mode
	}
	return locks, modes, nil
}

func snapProcesses(ctx context.Context, tx pgx.Tx, out Snap) error {
	rows, err := sandboxsql.New(tx).ListSnapProcesses(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		w, err := engine.DecodeDefinition(r.Definition)
		if err != nil {
			return fmt.Errorf("processo %s: %w", r.Key, err)
		}
		norm, _ := json.Marshal(w)
		var def any
		_ = json.Unmarshal(norm, &def)
		out.add(&Obj{Kind: kindProcess, Key: r.Key, Name: r.Name, Def: w, Data: map[string]any{"name": r.Name, "description": r.Description, "type": r.TypeKey,
			"priority": int(r.Priority), "applies_when": r.AppliesWhen, "archived": r.Archived, "definition": def}})
	}
	return nil
}

func snapMisc(ctx context.Context, tx pgx.Tx, out Snap) error {
	q := sandboxsql.New(tx)
	gates, err := q.ListSnapGates(ctx)
	if err != nil {
		return err
	}
	for _, g := range gates {
		out.add(&Obj{Kind: kindGate, Key: g.Environment, Name: g.Environment, Data: map[string]any{"mode": g.Mode, "rules": decodeJSON(g.Rules),
			"override_enabled": g.OverrideEnabled, "override_hours": int(g.OverrideHours)}})
	}
	bodies, err := q.ListSnapBodies(ctx)
	if err != nil {
		return err
	}
	for _, b := range bodies {
		out.add(&Obj{Kind: kindBody, Key: b.ID, Name: b.Name, Data: map[string]any{"name": b.Name, "kind": b.Kind, "description": b.Description,
			"approval_limit_cents": b.ApprovalLimitCents, "quorum": b.Quorum, "archived": b.Archived, "inline_decision": b.InlineDecision}})
	}
	catalogs, err := q.ListSnapCatalogs(ctx)
	if err != nil {
		return err
	}
	for _, c := range catalogs {
		out.add(&Obj{Kind: kindCatalog, Key: c.Key, Name: c.Name, Data: map[string]any{"name": c.Name, "description": c.Description, "definition": decodeJSON(c.Definition)}})
	}
	return nil
}
