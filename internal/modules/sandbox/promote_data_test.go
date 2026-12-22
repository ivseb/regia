package sandbox

import (
	"encoding/json"
	"testing"
)

// I dati di un tipo, passati per la mappa generica dello snapshot, tornano con gli stessi tipi.
func TestTypeDataFromSnapshotMap(t *testing.T) {
	plural := "Richieste"
	o := &Obj{Data: map[string]any{"name": "Richiesta", "plural_name": &plural, "description": "", "icon": (*string)(nil), "color": (*string)(nil),
		"portal": true, "archived": false, "labels": map[string]any{"it": "Richiesta"}, "lock_mode": "custom",
		"data_locks": map[string]any{"estimate": "review"},
		"fields": map[string]any{"punti": map[string]any{"required": true, "default": nil, "ordinal": 2, "private": false, "show_in_list": true,
			"condition": nil, "section": "", "visible_when": "", "required_from": "", "editable_until": ""}}}}
	d, err := dataOf[typeData](o)
	if err != nil {
		t.Fatal(err)
	}
	if d.PluralName == nil || *d.PluralName != "Richieste" || d.Icon != nil || !d.Portal || d.LockMode != "custom" || d.DataLocks["estimate"] != "review" {
		t.Errorf("tipo: %+v", d)
	}
	f := d.Fields["punti"]
	if !f.Required || f.Ordinal != 2 || sqlJSON(f.Default) != nil || f.EditableUntil == nil || *f.EditableUntil != "" {
		t.Errorf("campo del tipo: %+v", f)
	}
	if string(sqlJSON(d.Labels)) != `{"it":"Richiesta"}` {
		t.Errorf("etichette: %s", d.Labels)
	}
}

// Un valore assente o «null» arriva alla query come NULL, non come il JSON «null».
func TestSQLJSON(t *testing.T) {
	if sqlJSON(nil) != nil || sqlJSON(json.RawMessage("null")) != nil {
		t.Error("assente e null devono essere NULL")
	}
	if string(sqlJSON(json.RawMessage(`{"a":1}`))) != `{"a":1}` {
		t.Error("un oggetto resta com'è")
	}
}

func TestDecodeJSONKeepsGenericShape(t *testing.T) {
	if decodeJSON(nil) != nil {
		t.Error("colonna nulla")
	}
	v, ok := decodeJSON([]byte(`{"b": 1, "a": [true]}`)).(map[string]any)
	if !ok || v["b"] != float64(1) {
		t.Errorf("oggetto: %v", v)
	}
	// L'impronta usa le chiavi ordinate, indipendenti dall'ordine di PostgreSQL.
	o := &Obj{Data: map[string]any{"x": decodeJSON([]byte(`{"bb": 1, "a": 2}`))}}
	o.seal()
	p := &Obj{Data: map[string]any{"x": decodeJSON([]byte(`{"a": 2, "bb": 1}`))}}
	p.seal()
	if o.Hash != p.Hash {
		t.Error("l'impronta dipende dall'ordine delle chiavi")
	}
}

func TestPromotionJSON(t *testing.T) {
	raw, _ := json.Marshal(Promotion{ID: "i", PromotedBy: "Ada"})
	var got map[string]any
	_ = json.Unmarshal(raw, &got)
	if got["items"] != nil || got["summary"] != nil || got["promoted_by"] != "Ada" {
		t.Errorf("storico: %s", raw)
	}
	if _, ok := got["items"]; !ok {
		t.Error("items deve esserci anche se nullo")
	}
}
