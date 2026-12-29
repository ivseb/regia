package portal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/report/internal/portalsql"
)

// ---------------------------------------------------------------------------
// Vista del richiedente

// StepField è un campo di un passo come lo vede il richiedente. Etichetta vuota per un dato della domanda: vale quella di prodotto.
type StepField struct {
	Key         string `json:"key"`
	Std         bool   `json:"std,omitempty"`
	Label       string `json:"label"`
	Help        string `json:"help,omitempty"`
	Required    bool   `json:"required,omitempty"`
	VisibleWhen string `json:"visible_when,omitempty"`
}

// StepView è un passo del wizard del portale con i campi già risolti (etichetta, aiuto, obbligo e condizione).
type StepView struct {
	Preset string      `json:"preset,omitempty"`
	Title  string      `json:"title,omitempty"`
	Intro  string      `json:"intro,omitempty"`
	Fields []StepField `json:"fields"`
}

// EntryView è una voce con il modulo risolto: i campi del tipo con etichetta, aiuto, obbligo e condizione della voce.
type EntryView struct {
	Key         string             `json:"key"`
	Label       string             `json:"label"`
	Description string             `json:"description"`
	Category    string             `json:"category"`
	Icon        string             `json:"icon"`
	Type        string             `json:"type"`
	Intro       string             `json:"intro,omitempty"`
	TitleLabel  string             `json:"title_label,omitempty"`
	DescLabel   string             `json:"desc_label,omitempty"`
	Steps       []StepView         `json:"steps"`
	Fields      []engine.FieldView `json:"fields"`
	// DescRequired: la descrizione del bisogno è obbligatoria all'invio (il processo in vigore la chiede).
	DescRequired bool `json:"desc_required,omitempty"`
	// Sponsor: «requester» se il modulo chiede al richiedente chi è lo sponsor; SponsorText dice, negli
	// altri casi, chi lo indicherà.
	Sponsor     string `json:"sponsor,omitempty"`
	SponsorText string `json:"sponsor_text,omitempty"`
}

// entryStep costruisce un passo del modulo; i campi personalizzati finiscono anche nell'elenco dei campi della vista.
// Restituisce quanti campi erano il canale nascosto.
func entryStep(v *EntryView, st FormStep, views []engine.FieldView, need map[string]bool) (StepView, int) {
	sv := StepView{Preset: st.Preset, Title: st.Title, Intro: st.Intro, Fields: []StepField{}}
	hidden := 0
	for _, ff := range st.Fields {
		if i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == ff.Key && !x.Archived }); i >= 0 && !ff.Std && portalChannel(views[i]) != nil {
			hidden++
			continue
		}
		sf := StepField(ff)
		if ff.Std && ff.Key == "requesting_unit_id" && need["unit"] {
			sf.Required = true // il processo in vigore chiede l'unità richiedente per inviare
		}
		if !ff.Std {
			fv, ok := customFieldView(views, ff, &sf)
			if !ok {
				continue
			}
			v.Fields = append(v.Fields, fv)
		}
		sv.Fields = append(sv.Fields, sf)
	}
	return sv, hidden
}

// customFieldView applica a un campo del processo le etichette e gli obblighi che la voce di catalogo gli dà.
func customFieldView(views []engine.FieldView, ff FormField, sf *StepField) (engine.FieldView, bool) {
	i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == ff.Key && !x.Archived })
	if i < 0 {
		return engine.FieldView{}, false
	}
	fv := views[i]
	if ff.Label != "" {
		fv.Name = ff.Label
	}
	if ff.Help != "" {
		fv.Help = ff.Help
	}
	if ff.Required {
		fv.Required, fv.RequiredNow = true, true
	}
	if ff.VisibleWhen != "" {
		fv.VisibleWhen = ff.VisibleWhen
	}
	sf.Label = fv.Name
	sf.Required = fv.Required
	sf.VisibleWhen = fv.VisibleWhen
	return fv, true
}

func (s *Service) entryView(ctx context.Context, tx pgx.Tx, e Entry, f EntryForm) (*EntryView, error) {
	v := &EntryView{Key: e.Key, Label: e.Label, Description: e.Description, Category: e.Category, Icon: e.Icon, Type: e.Type,
		Intro: f.Intro, TitleLabel: f.TitleLabel, DescLabel: f.DescLabel, Steps: []StepView{}, Fields: []engine.FieldView{},
		Sponsor: f.Sponsor.Mode, SponsorText: sponsorText(f.Sponsor.Mode)}
	need, err := s.Eng.FactsRequiredOnSend(ctx, tx, e.Type)
	if err != nil {
		return nil, err
	}
	v.DescRequired = need["description"]
	views, err := s.Eng.TypeFields(ctx, tx, e.Type)
	if err != nil && !errors.Is(err, engine.ErrNotFound) {
		return nil, err
	}
	for _, st := range f.Steps {
		sv, hidden := entryStep(v, st, views, need)
		// Un passo fatto solo del canale (che il portale compila da sé) non si mostra.
		if hidden > 0 && len(sv.Fields) == 0 {
			continue
		}
		v.Steps = append(v.Steps, sv)
	}
	return v, nil
}

// portalChannel: l'opzione «Portale» del campo «Canale» (chiave canale o channel, di scelta), se c'è. Il canale da cui
// è arrivata la richiesta è un dato interno: dal portale non si chiede al richiedente, si valorizza da solo.
func portalChannel(f engine.FieldView) *engine.OptionView {
	if (f.Key != "canale" && f.Key != "channel") || f.DataType != "enum" {
		return nil
	}
	for i, o := range f.Options {
		if !o.Archived && strings.EqualFold(strings.TrimSpace(o.Name), "portale") {
			return &f.Options[i]
		}
	}
	return nil
}

// Reasons sono le motivazioni che l'organizzazione ha scelto per le richieste.
func Reasons(ctx context.Context, tx pgx.Tx) (demand.Drivers, error) {
	return demand.ListDrivers(ctx, tx)
}

// DraftFacts: i fatti per le condizioni dei campi, come li costruisce il modulo (nomi delle opzioni, tipo, motivazione).
func DraftFacts(views []engine.FieldView, drivers demand.Drivers, d Draft) engine.Facts {
	f := engine.Facts{}
	f.Set("type", d.Type)
	if v, ok := d.Data["driver"].(string); ok && v != "" {
		// Come la richiesta (demand.facts): la chiave e la parola italiana che il costruttore suggerisce.
		f.Set("driver", drivers.Words(v)...)
	}
	b, _ := d.Data["is_mandatory"].(bool)
	f.Set("mandatory", b)
	raw, _ := d.Data["fields"].(map[string]any)
	for _, fv := range views {
		val, ok := raw[fv.Key]
		if !ok || val == nil || val == "" {
			continue
		}
		list, isList := val.([]any)
		if !isList {
			list = []any{val}
		}
		for _, x := range list {
			if fv.DataType == "enum" || fv.DataType == "version" {
				name := fmt.Sprint(x)
				for _, o := range fv.Options {
					if o.ID == name {
						name = o.Name
					}
				}
				f.Set(fv.Key, name)
			} else {
				f.Set(fv.Key, x)
			}
		}
	}
	return f
}

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// I campi personalizzati sono scelti dall'utente nel catalogo: per questo i loro valori viaggiano in mappe.
//
// checkEntryData: i campi della bozza devono essere quelli del modulo; quelli nascosti dalla condizione si scartano
// e i visibili obbligatori vanno compilati. Restituisce i campi da salvare nell'elemento.
func (s *Service) checkEntryData(ctx context.Context, tx pgx.Tx, e *Entry, d Draft) (map[string]any, error) {
	views, err := s.Eng.TypeFields(ctx, tx, e.Type)
	if err != nil && !errors.Is(err, engine.ErrNotFound) {
		return nil, err
	}
	drivers, err := demand.ListDrivers(ctx, tx)
	if err != nil {
		return nil, err
	}
	facts := DraftFacts(views, drivers, d)
	raw, _ := d.Data["fields"].(map[string]any)
	planned := map[string]FormField{}
	var order []FormField
	for _, st := range e.Form.Steps {
		for _, f := range st.Fields {
			if !f.Std {
				planned[f.Key] = f
			}
			order = append(order, f)
		}
	}
	out, err := plannedEntryValues(raw, planned, views, facts)
	if err != nil {
		return nil, err
	}
	setPortalChannel(out, order, views)
	if err := requireEntryFields(out, order, views, facts, d); err != nil {
		return nil, err
	}
	return out, nil
}

// fieldVisible dice se la condizione del campo (o, in mancanza, quella di base del processo) vale per i fatti della bozza.
func fieldVisible(facts engine.Facts, f FormField, base string) bool {
	cond := f.VisibleWhen
	if cond == "" {
		cond = base
	}
	if cond == "" {
		return true
	}
	c, err := engine.ParseCondition(cond)
	return err != nil || c.Eval(facts)
}

// plannedEntryValues tiene i valori dei campi previsti dal modulo e visibili, scartando i vuoti e i nascosti.
func plannedEntryValues(raw map[string]any, planned map[string]FormField, views []engine.FieldView, facts engine.Facts) (map[string]any, error) {
	out := map[string]any{}
	for k, v := range raw {
		f, ok := planned[k]
		if !ok {
			return nil, engine.InvalidParams("validation.report.portal_field_not_planned", "fields", map[string]any{"field": k}, "il campo «%s» non è previsto nel portale", k)
		}
		base := ""
		if i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == k }); i >= 0 {
			base = views[i].VisibleWhen
		}
		if !fieldVisible(facts, f, base) {
			continue
		}
		if !emptyValue(v) {
			out[k] = v
		}
	}
	return out, nil
}

// setPortalChannel imposta il canale d'origine: non lo sceglie il richiedente, è «Portale» se l'opzione esiste.
func setPortalChannel(out map[string]any, order []FormField, views []engine.FieldView) {
	for _, f := range order {
		if i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == f.Key && !x.Archived }); i >= 0 && !f.Std {
			if o := portalChannel(views[i]); o != nil {
				if views[i].Multi {
					out[f.Key] = []any{o.ID}
				} else {
					out[f.Key] = o.ID
				}
			}
		}
	}
}

// requireEntryFields rifiuta la bozza se un campo obbligatorio e visibile è vuoto.
func requireEntryFields(out map[string]any, order []FormField, views []engine.FieldView, facts engine.Facts, d Draft) error {
	for _, f := range order {
		if !f.Required || !fieldVisible(facts, f, "") {
			continue
		}
		var v any
		if f.Std {
			v = d.Data[f.Key]
			if b, ok := v.(bool); ok && !b {
				v = nil
			}
		} else {
			v = out[f.Key]
		}
		if emptyValue(v) {
			label := f.Label
			if label == "" {
				label = f.Key
				if i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == f.Key }); i >= 0 {
					label = views[i].Name
				}
			}
			return engine.InvalidParams("validation.portal.field_required", "fields", map[string]any{"field": label}, "il campo «%s» è obbligatorio", label)
		}
	}
	return nil
}

// route applica le regole della voce all'elemento appena creato: tutte quelle la cui condizione è vera.
func (s *Service) route(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, routes []Route) error {
	if len(routes) == 0 {
		return nil
	}
	facts, err := s.Eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return err
	}
	q := portalsql.New(tx)
	for _, r := range routes {
		c, err := engine.ParseCondition(r.When)
		if err != nil || !c.Eval(facts) {
			continue
		}
		note := []string{}
		if r.Role != "" {
			member, group := "", r.GroupID
			if r.TeamID != "" {
				lead, err := q.TeamLead(ctx, r.TeamID)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if lead != nil {
					member = *lead
				}
			}
			if member == "" && group == "" {
				note = append(note, "nessun referente")
			} else if err := engine.SetStakeholder(ctx, tx, actor, el.ID, r.Role, member, group, false); err != nil {
				return err
			}
			note = append(note, r.Role)
		}
		for _, name := range []string{priorityTags[r.Priority], strings.TrimSpace(r.Label)} {
			if name == "" {
				continue
			}
			if err := q.InsertTag(ctx, name); err != nil {
				return err
			}
			if err := q.TagElement(ctx, portalsql.TagElementParams{ElementID: el.ID, Name: name}); err != nil {
				return err
			}
			note = append(note, name)
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "rule", "portal_routing",
			routingRule{Rule: "Instradamento del portale", Action: "assign_role", Note: strings.Join(note, ", ")}, nil); err != nil {
			return err
		}
	}
	return nil
}
