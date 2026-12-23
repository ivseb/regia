package sandbox

import (
	"encoding/json"
	"sort"

	"regia/internal/engine"
)

// Change è una differenza leggibile: attributo (con eventuale voce annidata: un campo del tipo,
// un'opzione) e valori prima (principale) e dopo (prova). Detail «+» e «-» indicano una voce annidata
// aggiunta o tolta.
type Change struct {
	Attr string `json:"attr"`
	Sub  string `json:"sub,omitempty"`
	// SubName: il nome leggibile della voce (per i blocchi dei dati: «Stima massima», non «estimate_max»).
	SubName string `json:"sub_name,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Before  any    `json:"before"`
	After   any    `json:"after"`
}

// Item è un oggetto di configurazione nel confronto tra principale e prova: tipo, chiave, tipo di cambiamento
// (added, modified, removed), se è in conflitto e l'elenco delle differenze; per i processi anche le
// definizioni prima e dopo.
type Item struct {
	Kind      string           `json:"kind"`
	Key       string           `json:"key"`
	Name      string           `json:"name"`
	Change    string           `json:"change"` // added | modified | removed
	Conflict  bool             `json:"conflict"`
	Changes   []Change         `json:"changes"`
	BeforeDef *engine.Workflow `json:"before_def,omitempty"`
	AfterDef  *engine.Workflow `json:"after_def,omitempty"`
}

func same(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func sortedKeys(a, b map[string]any) []string {
	set := map[string]bool{}
	for k := range a {
		set[k] = true
	}
	for k := range b {
		set[k] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// diffData elenca le differenze tra due oggetti; «fields» e «options» si scompongono per voce.
func diffData(kind string, before, after map[string]any) []Change {
	out := []Change{}
	for _, attr := range sortedKeys(before, after) {
		b, a := before[attr], after[attr]
		if (attr == "definition" && kind == kindProcess) || same(b, a) {
			continue
		}
		bm, bok := b.(map[string]any)
		am, aok := a.(map[string]any)
		byEntry := (bok || b == nil) && (aok || a == nil)
		switch {
		case (attr == "data_locks" || attr == "lock_corrections") && byEntry:
			out = append(out, diffLocks(attr, bm, am)...)
		case (attr == "fields" || attr == "options") && byEntry:
			out = append(out, diffEntries(attr, bm, am)...)
		default:
			out = append(out, Change{Attr: attr, Before: b, After: a})
		}
	}
	return out
}

// diffLocks dà un dato per riga: «stima: fino a Valutazione → fino a Prioritizzazione».
func diffLocks(attr string, bm, am map[string]any) []Change {
	out := []Change{}
	for _, sub := range sortedKeys(bm, am) {
		if !same(bm[sub], am[sub]) {
			out = append(out, Change{Attr: attr, Sub: sub, Before: bm[sub], After: am[sub]})
		}
	}
	return out
}

// diffEntries scompone campi e opzioni: voce aggiunta, tolta o cambiata nelle sue proprietà.
func diffEntries(attr string, bm, am map[string]any) []Change {
	out := []Change{}
	for _, sub := range sortedKeys(bm, am) {
		sb, sa := bm[sub], am[sub]
		switch {
		case sb == nil:
			out = append(out, Change{Attr: attr, Sub: sub, Detail: "+"})
		case sa == nil:
			out = append(out, Change{Attr: attr, Sub: sub, Detail: "-"})
		default:
			sbm, _ := sb.(map[string]any)
			sam, _ := sa.(map[string]any)
			for _, d := range sortedKeys(sbm, sam) {
				if !same(sbm[d], sam[d]) {
					out = append(out, Change{Attr: attr, Sub: sub, Detail: d, Before: sbm[d], After: sam[d]})
				}
			}
		}
	}
	return out
}

// nameLocks dà il nome del dato alle righe dei blocchi per fase (i nomi li registra il modulo).
func nameLocks(typeKey string, changes []Change) {
	names := map[string]string{}
	for _, d := range engine.LockableOf(typeKey) {
		names[d.Key] = d.Name
	}
	for i := range changes {
		if changes[i].Attr == "data_locks" || changes[i].Attr == "lock_corrections" {
			changes[i].SubName = names[changes[i].Sub]
		}
	}
}

// ComputeDiff confronta la prova con il principale a partire dalla baseline.
func ComputeDiff(main, sbx Snap, baseline map[string]string) []Item {
	keys := map[string]bool{}
	for k := range main {
		keys[k] = true
	}
	for k := range sbx {
		keys[k] = true
	}
	for k := range baseline {
		keys[k] = true
	}
	order := map[string]int{}
	for i, k := range Kinds {
		order[k] = i
	}
	items := []Item{}
	for k := range keys {
		base, hadBase := baseline[k]
		if it, ok := diffItem(main[k], sbx[k], base, hadBase); ok {
			items = append(items, it)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if order[items[i].Kind] != order[items[j].Kind] {
			return order[items[i].Kind] < order[items[j].Kind]
		}
		return items[i].Name < items[j].Name
	})
	return items
}

// diffItem confronta un oggetto tra principale (m) e prova (s); false se non c'è nulla da mostrare.
func diffItem(m, s *Obj, base string, hadBase bool) (Item, bool) {
	var kind, key, name string
	switch {
	case s != nil:
		kind, key, name = s.Kind, s.Key, s.Name
	case m != nil:
		kind, key, name = m.Kind, m.Key, m.Name
	default:
		return Item{}, false
	}
	if s != nil && hadBase && s.Hash == base {
		return Item{}, false // la prova non l'ha toccato
	}
	it := Item{Kind: kind, Key: key, Name: name, Changes: []Change{}}
	switch {
	case s != nil && m == nil:
		it.Change = "added"
		it.Changes = diffData(kind, map[string]any{}, s.Data)
	case s != nil:
		if m.Hash == s.Hash {
			return Item{}, false // già uguale nel principale
		}
		it.Change = "modified"
		it.Changes = diffData(kind, m.Data, s.Data)
		if kind == kindType {
			nameLocks(key, it.Changes)
		}
		it.Conflict = hadBase && m.Hash != base
	default: // s == nil: tolto nella prova
		if !hadBase || kind == kindCatalog || m.Data["archived"] == true {
			return Item{}, false
		}
		it.Change = "removed"
		it.Conflict = m.Hash != base
	}
	if kind == kindProcess {
		processDefs(&it, m, s)
	}
	return it, true
}

// processDefs allega le due definizioni di un processo, solo se la definizione è cambiata.
func processDefs(it *Item, m, s *Obj) {
	if s != nil {
		it.AfterDef = s.Def
	}
	if m != nil {
		it.BeforeDef = m.Def
	}
	if s != nil && m != nil && same(m.Data["definition"], s.Data["definition"]) {
		it.BeforeDef, it.AfterDef = nil, nil
	}
}
