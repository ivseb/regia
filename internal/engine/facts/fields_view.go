package facts

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/fields"
	"regia/internal/engine/internal/fieldsql"
)

// FieldView è un campo del tipo come lo vede l'interfaccia: definizione, regole
// dell'associazione e, nel dettaglio di un elemento, valore e stato.
type FieldView struct {
	Key          string               `json:"key"`
	Name         string               `json:"name"`
	DataType     string               `json:"data_type"`
	Multi        bool                 `json:"multi"`
	Help         string               `json:"help,omitempty"`
	Section      string               `json:"section"`
	Ordinal      int                  `json:"ordinal"`
	Required     bool                 `json:"required"`
	RequiredFrom string               `json:"required_from,omitempty"`
	VisibleWhen  string               `json:"visible_when,omitempty"`
	Archived     bool                 `json:"archived,omitempty"`
	Settings     fields.FieldSettings `json:"settings"`
	Default      any                  `json:"default,omitempty"`
	Options      []fields.OptionView  `json:"options,omitempty"`
	// Solo nel dettaglio di un elemento.
	Value       any                        `json:"value,omitempty"`
	Visible     bool                       `json:"visible"`
	RequiredNow bool                       `json:"required_now"`
	Labels      map[string]fields.RefLabel `json:"labels,omitempty"`
	// EditableUntil: fase fino a cui il campo si modifica (fields_blocks.go).
	EditableUntil string `json:"editable_until,omitempty"`
	// Locked: solo nel dettaglio, il blocco in vigore (sola lettura, con il motivo e il rimedio).
	Locked *fields.FieldLock `json:"locked,omitempty"`
	// Campi calcolati, solo nel dettaglio: da quali campi dipende il valore e l'eventuale forzatura.
	DependsOn []FieldRef     `json:"depends_on,omitempty"`
	Override  *FieldOverride `json:"override,omitempty"`
}

// FieldRef è un campo citato da un altro (chiave e nome).
type FieldRef struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// FieldOverride è la forzatura del valore di un campo calcolato, con la motivazione data.
type FieldOverride struct {
	Reason string `json:"reason"`
	At     string `json:"at,omitempty"`
}

func viewOf(d fields.FieldDef) FieldView {
	return FieldView{Key: d.Key, Name: d.Name, DataType: d.DataType, Multi: d.Multi, Help: d.Help, Section: d.Section,
		Ordinal: d.Ordinal, Required: d.Required, RequiredFrom: d.RequiredFrom, EditableUntil: d.EditableUntil, VisibleWhen: d.VisibleWhen,
		Archived: d.Archived, Settings: d.Settings, Default: d.Default, Visible: true}
}

func withOptions(ctx context.Context, tx pgx.Tx, defs []fields.FieldDef, views []FieldView) error {
	var sets []string
	for _, d := range defs {
		if d.OptionSetID != nil {
			sets = append(sets, *d.OptionSetID)
		}
	}
	opts, err := fields.OptionsOf(ctx, tx, sets)
	if err != nil {
		return err
	}
	for i, d := range defs {
		if d.OptionSetID != nil {
			views[i].Options = opts[*d.OptionSetID]
		}
	}
	return nil
}

// TypeFields elenca i campi del tipo per i form di creazione (senza gli archiviati).
func (s *Service) TypeFields(ctx context.Context, tx pgx.Tx, typeKey string) ([]FieldView, error) {
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	all, err := fields.LoadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return nil, err
	}
	defs := make([]fields.FieldDef, 0, len(all))
	for _, d := range all {
		if !d.Archived {
			defs = append(defs, d)
		}
	}
	views := make([]FieldView, len(defs))
	for i, d := range defs {
		views[i] = viewOf(d)
		views[i].RequiredNow = d.Required && d.VisibleWhen == ""
	}
	if err := withOptions(ctx, tx, defs, views); err != nil {
		return nil, err
	}
	// Le etichette dei valori predefiniti (persone, gruppi, elementi) per mostrarli nel form.
	labels, err := refLabels(ctx, tx, defs, func(d fields.FieldDef) any { return d.Default })
	if err != nil {
		return nil, err
	}
	for i, d := range defs {
		views[i].Labels = labels[d.Key]
	}
	return views, nil
}

// viewInputs legge fasi e fatti dell'elemento solo se almeno un campo li richiede.
func (s *Service) viewInputs(ctx context.Context, tx pgx.Tx, el *core.Element, defs []fields.FieldDef) ([]core.State, core.Facts, error) {
	var states []core.State
	var facts core.Facts
	var err error
	for _, d := range defs {
		if (d.Required || d.RequiredFrom != "") && states == nil {
			fl, err := s.FlowOf(ctx, tx, el)
			if err != nil {
				return nil, nil, err
			}
			states = fl.States
			if states == nil {
				states = []core.State{}
			}
		}
		if d.VisibleWhen != "" && facts == nil {
			if facts, err = s.ElementFacts(ctx, tx, el); err != nil {
				return nil, nil, err
			}
		}
	}
	return states, facts, nil
}

// fillComputedView aggiunge alla vista di un campo calcolato le dipendenze (con il nome) e l'eventuale forzatura.
func (s *Service) fillComputedView(ctx context.Context, tx pgx.Tx, el *core.Element, d fields.FieldDef, all []fields.FieldDef, v *FieldView) {
	// La tabella resta in configurazione: nella scheda servono solo da dove viene il valore e l'eventuale forzatura.
	f := *d.Settings.Formula
	f.Cells = nil
	v.Settings.Formula = &f
	for _, k := range f.Deps() {
		ref := FieldRef{Key: k, Name: k}
		found := false
		for _, o := range all {
			if o.Key == k {
				ref.Name, found = o.Name, true
			}
		}
		if !found {
			// Un campo che il tipo non porta a livello di organizzazione (di un progetto, di uno spazio): il nome è nella definizione.
			if name, err := fieldsql.New(tx).FieldNameByKey(ctx, k); err == nil && name != "" {
				ref.Name = name
			}
		}
		v.DependsOn = append(v.DependsOn, ref)
	}
	if ov, ok := fields.OverridesOf(el.Fields)[d.Key].(map[string]any); ok {
		reason, _ := ov["reason"].(string)
		at, _ := ov["at"].(string)
		v.Override = &FieldOverride{Reason: reason, At: at}
	}
}

// FieldViews restituisce i campi dell'elemento con valore, visibilità e obbligatorietà
// nella fase attuale. I campi archiviati compaiono solo se hanno un valore (in sola lettura).
func (s *Service) FieldViews(ctx context.Context, tx pgx.Tx, el *core.Element) ([]FieldView, error) {
	all, err := fields.LoadTypeFields(ctx, tx, el.TypeID)
	if err != nil {
		return nil, err
	}
	defs := make([]fields.FieldDef, 0, len(all))
	for _, d := range all {
		if !d.Archived || !fields.IsEmptyValue(el.Fields[d.Key]) {
			defs = append(defs, d)
		}
	}
	views := make([]FieldView, len(defs))
	if len(defs) == 0 {
		return views, nil
	}
	states, facts, err := s.viewInputs(ctx, tx, el, defs)
	if err != nil {
		return nil, err
	}
	var pos *fields.LockPos
	for i, d := range defs {
		v := viewOf(d)
		v.Value = el.Fields[d.Key]
		if d.DataType == "computed" && d.Settings.Formula != nil {
			s.fillComputedView(ctx, tx, el, d, all, &v)
		}
		v.Visible = d.VisibleWith(facts)
		v.RequiredNow = v.Visible && (d.Required || d.RequiredFrom != "") && d.RequiredIn(states, el.State)
		if d.EditableUntil != "" {
			if pos == nil {
				if pos, err = s.LockPosition(ctx, tx, el); err != nil {
					return nil, err
				}
			}
			if pos.LockedAfter(d.EditableUntil) {
				v.Locked = &fields.FieldLock{Key: d.Key, Name: d.Name, Phase: pos.Phase, Until: pos.CanonicalPhase(d.EditableUntil), Field: true}
			}
		}
		views[i] = v
	}
	if err := withOptions(ctx, tx, defs, views); err != nil {
		return nil, err
	}
	labels, err := refLabels(ctx, tx, defs, func(d fields.FieldDef) any { return el.Fields[d.Key] })
	if err != nil {
		return nil, err
	}
	for i, d := range defs {
		views[i].Labels = labels[d.Key]
	}
	return views, nil
}

// refLabels risolve i riferimenti (persone, gruppi, elementi) dei valori in etichette,
// con una query per genere: campo → id → etichetta.
func refLabels(ctx context.Context, tx pgx.Tx, defs []fields.FieldDef, value func(fields.FieldDef) any) (map[string]map[string]fields.RefLabel, error) {
	ids := map[string][]string{} // genere → id
	for _, d := range defs {
		switch d.DataType {
		case "member", "group", "element":
			ids[d.DataType] = append(ids[d.DataType], fields.StringsOf(value(d))...)
		}
	}
	found, err := fields.RefLabelsFound(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]fields.RefLabel{}
	for _, d := range defs {
		switch d.DataType {
		case "member", "group", "element":
			for _, id := range fields.StringsOf(value(d)) {
				if l, ok := found[id]; ok {
					if out[d.Key] == nil {
						out[d.Key] = map[string]fields.RefLabel{}
					}
					out[d.Key][id] = l
				}
			}
		}
	}
	return out, nil
}

// setMoneyFacts scrive nei fatti importi e valute di un campo importo.
func setMoneyFacts(f core.Facts, d fields.FieldDef, vals []any) {
	var amounts, currencies []any
	for _, x := range vals {
		if m, ok := x.(map[string]any); ok {
			amounts = append(amounts, m["amount"])
			currencies = append(currencies, m["currency"])
		}
	}
	f.Set(d.Key, amounts...)
	f.Set(d.Key+".currency", currencies...)
}

// readableRefValues traduce gli id di un campo a riferimento nei nomi o nelle chiavi leggibili.
func readableRefValues(d fields.FieldDef, ids []string, opts map[string][]fields.OptionView, labels map[string]map[string]fields.RefLabel) []any {
	var out []any
	for _, id := range ids {
		switch d.DataType {
		case "enum", "version", "state":
			if d.OptionSetID != nil {
				for _, o := range opts[*d.OptionSetID] {
					if o.ID == id {
						out = append(out, o.Name)
					}
				}
			}
		case "element":
			if l, ok := labels[d.Key][id]; ok {
				out = append(out, l.Key, l.Label)
			}
		default:
			if l, ok := labels[d.Key][id]; ok {
				out = append(out, l.Label)
			}
		}
	}
	return out
}

// fieldFacts (fields è la mappa dei valori dei campi, di forma libera) aggiunge ai fatti i valori dei campi personalizzati, in forma leggibile:
// opzioni, persone e gruppi per nome, elementi per chiave e titolo, importi in unità.
func fieldFacts(ctx context.Context, tx pgx.Tx, defs []fields.FieldDef, fieldValues map[string]any, f core.Facts) error {
	var refDefs []fields.FieldDef
	for _, d := range defs {
		v, ok := fieldValues[d.Key]
		if !ok || v == nil {
			continue
		}
		vals, isList := v.([]any)
		if !isList {
			vals = []any{v}
		}
		switch d.DataType {
		case "enum", "version", "state", "member", "group", "element":
			refDefs = append(refDefs, d)
		case "money":
			setMoneyFacts(f, d, vals)
		default:
			f.Set(d.Key, vals...)
		}
	}
	if len(refDefs) == 0 {
		return nil
	}
	labels, err := refLabels(ctx, tx, refDefs, func(d fields.FieldDef) any { return fieldValues[d.Key] })
	if err != nil {
		return err
	}
	var sets []string
	for _, d := range refDefs {
		if d.OptionSetID != nil {
			sets = append(sets, *d.OptionSetID)
		}
	}
	opts, err := fields.OptionsOf(ctx, tx, sets)
	if err != nil {
		return err
	}
	for _, d := range refDefs {
		f.Set(d.Key, readableRefValues(d, fields.StringsOf(fieldValues[d.Key]), opts, labels)...)
	}
	return nil
}

// PageLabels risolve i riferimenti a elementi e gruppi dei campi personalizzati degli
// elementi di una pagina di risultati: due query al massimo, solo se ce ne sono.
func PageLabels(ctx context.Context, tx pgx.Tx, items []*core.Element) (map[string]fields.RefLabel, error) {
	if len(items) == 0 {
		return nil, nil
	}
	rows, err := fieldsql.New(tx).ReferenceFieldKinds(ctx)
	if err != nil {
		return nil, err
	}
	kinds := map[string]string{}
	for _, r := range rows {
		kinds[r.Key] = r.DataType
	}
	if len(kinds) == 0 {
		return nil, nil
	}
	var defs []fields.FieldDef
	fieldValues := map[string]any{}
	n := 0
	for _, el := range items {
		for key, kind := range kinds {
			if v, ok := el.Fields[key]; ok {
				n++
				fk := key + "#" + strconv.Itoa(n)
				defs = append(defs, fields.FieldDef{Key: fk, DataType: kind})
				fieldValues[fk] = v
			}
		}
	}
	if len(defs) == 0 {
		return nil, nil
	}
	labels, err := refLabels(ctx, tx, defs, func(d fields.FieldDef) any { return fieldValues[d.Key] })
	if err != nil {
		return nil, err
	}
	out := map[string]fields.RefLabel{}
	for _, m := range labels {
		for id, l := range m {
			out[id] = l
		}
	}
	return out, nil
}
