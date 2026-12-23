package ai

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/ai/masking"
	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// TriageInput è un elemento che la persona sta creando (non ancora salvato).
type TriageInput struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Fields sono gli elenchi propri del form (non campi del motore): probabilità e impatto della
	// matrice del rischio, applicazioni impattate dall'incidente, categoria e criterio di verifica
	// del requisito. Il modello propone un valore fra quelli dati; la persona accetta uno per uno.
	Fields []TriageFormField `json:"fields"`
}

// TriageFormField è un elenco del form: chiave, nome mostrato e valori ammessi.
type TriageFormField struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Multi   bool   `json:"multi"`
	Options []struct {
		Value string `json:"value"`
		Label string `json:"label"`
	} `json:"options"`
}

var formFieldKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// formFields controlla gli elenchi del form e li aggiunge ai campi da proporre (dopo quelli del
// motore, senza sostituirli): al massimo 8 elenchi da 200 valori, testi accorciati.
func formFields(in []TriageFormField, fields []triageField) ([]triageField, error) {
	if len(in) > 8 {
		return nil, invalid("fields", "ai.fields_invalid", "al massimo 8 elenchi")
	}
	for _, f := range in {
		if !formFieldKeyRe.MatchString(f.Key) || len(f.Options) == 0 || len(f.Options) > 200 {
			return nil, invalid("fields", "ai.fields_invalid", "elenco del form non valido")
		}
		if slices.ContainsFunc(fields, func(x triageField) bool { return x.key == f.Key }) {
			continue
		}
		tf := triageField{key: f.Key, name: clip.Runes(strings.TrimSpace(f.Name), 80), multi: f.Multi}
		if tf.name == "" {
			tf.name = f.Key
		}
		for _, o := range f.Options {
			v, l := clip.Runes(strings.TrimSpace(o.Value), 200), clip.Runes(strings.TrimSpace(o.Label), 200)
			if v == "" {
				continue
			}
			if l == "" {
				l = v
			}
			tf.options = append(tf.options, engine.OptionView{ID: v, Name: l})
		}
		if len(tf.options) > 0 {
			fields = append(fields, tf)
		}
	}
	return fields, nil
}

// TriageDuplicate è un elemento esistente che potrebbe essere lo stesso.
type TriageDuplicate struct {
	tools.Ref
	State  string `json:"state"`
	Reason string `json:"reason"`
}

// TriageField è un valore proposto per un campo del form, da accettare campo per campo.
type TriageField struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Value   any    `json:"value"`
	Display string `json:"display"`
	Reason  string `json:"reason"`
}

// TriageLink è un asset logico che la richiesta potrebbe «riguardare», da citare dopo il salvataggio.
type TriageLink struct {
	tools.Ref
	Reason string `json:"reason"`
}

// TriageResult è l'analisi alla creazione.
type TriageResult struct {
	Duplicates []TriageDuplicate `json:"duplicates"`
	Fields     []TriageField     `json:"fields"`
	Links      []TriageLink      `json:"links"`
	// Candidates: quanti elementi simili la ricerca testuale ha trovato prima del modello.
	Candidates int    `json:"candidates"`
	Unverified int    `json:"unverified,omitempty"`
	Status     Status `json:"status"`
}

// triageField è un campo proposto al modello: chiave, nome e valori ammessi.
type triageField struct {
	key, name string
	multi     bool
	options   []engine.OptionView
}

// driverOptions sono i driver della business request (campo di sistema del form).
var driverOptions = []engine.OptionView{{ID: "strategic", Name: "strategico"}, {ID: "regulatory", Name: "normativo"},
	{ID: "operational", Name: "operativo"}, {ID: "efficiency", Name: "efficienza"}, {ID: "risk", Name: "rischio"}}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}]{4,}`)

// searchWords sono le parole significative del testo, per la ricerca testuale «in alternativa».
func searchWords(text string, n int) string {
	stop := map[string]bool{"della": true, "delle": true, "degli": true, "nella": true, "nelle": true, "sono": true, "come": true, "anche": true,
		"questa": true, "questo": true, "quale": true, "dove": true, "quando": true, "perché": true, "with": true, "from": true, "that": true, "this": true}
	var out []string
	for _, w := range wordRe.FindAllString(strings.ToLower(text), -1) {
		if !stop[w] && !slices.Contains(out, w) {
			out = append(out, w)
			if len(out) == n {
				break
			}
		}
	}
	return strings.Join(out, " or ")
}

// similar trova gli elementi di quei tipi simili al testo: titolo simile (pg_trgm) oppure
// parole in comune (full-text, in alternativa), con l'ordine della somiglianza. Solo quelli che la
// persona può leggere.
func (s *Service) similar(ctx context.Context, tx pgx.Tx, actor engine.Actor, types []string, title, text string, n int) ([]*engine.Element, error) {
	words := searchWords(title+" "+text, 10)
	rows, err := aisql.New(tx).SimilarElements(ctx, aisql.SimilarElementsParams{Types: types, Title: title, Words: words, Haystack: title + " " + text, MaxRows: int64(n * 3)})
	if err != nil {
		return nil, err
	}
	ids := convertAll(rows, func(r aisql.SimilarElementsRow) string { return r.ID })
	var out []*engine.Element
	for _, id := range ids {
		el, err := s.o.Tools.Engine.Get(ctx, tx, actor, id)
		if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, el)
		if len(out) == n {
			break
		}
	}
	return out, nil
}

const triageTask = `Compito: la persona sta creando un elemento nuovo (fra <data source="nuovo elemento">). Regia ha già cercato con la ricerca testuale:
- gli elementi esistenti simili (fra <data source="similar">): indica solo quelli che sono probabilmente LO STESSO bisogno, cioè duplicati, con il motivo in una frase; non quelli solo vicini di argomento;
- i campi del form con i valori ammessi (fra <data source="fields">): proponi un valore solo dove il testo lo fa capire con buona sicurezza (tipo, priorità o urgenza, categoria…), usando esattamente uno dei valori ammessi;
- gli asset logici che potrebbe riguardare (fra <data source="collegamenti possibili">): indica quelli di cui il testo parla davvero.
Se non sei sicuro, lascia l'elenco vuoto.

Rispondi solo con un oggetto JSON, senza altro testo:
{"duplicates":[{"element":"DEM-3","reason":"…"}],"fields":[{"field":"chiave","value":"valore ammesso","reason":"…"}],"links":[{"element":"AST-3","reason":"…"}]}`

// Triage analizza un elemento in creazione: duplicati probabili e classificazione proposta
// (funzione «triage», livello rapido). Prima la ricerca testuale già esistente, poi il
// modello rilegge (niente vettori). La persona accetta campo per campo.
func (s *Service) Triage(ctx context.Context, tenantID string, actor engine.Actor, lang string, in TriageInput) (*TriageResult, error) {
	if actor.MemberID == "" || s.o.Tools == nil || s.o.Tools.Engine == nil {
		return nil, ErrForbidden
	}
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(in.Title) < 3 || utf8.RuneCountInString(in.Title) > 500 {
		return nil, invalid("title", "ai.title_invalid", "scrivi un titolo di almeno 3 caratteri")
	}
	in.Description = clip.Runes(in.Description, 8000)
	td, err := s.loadTriage(ctx, tenantID, actor, in)
	if err != nil {
		return nil, err
	}
	masker := td.masker
	out := &TriageResult{Duplicates: []TriageDuplicate{}, Fields: []TriageField{}, Links: []TriageLink{}, Candidates: len(td.dups)}
	user := triageUserPrompt(td, in)
	system := fmt.Sprintf(cardSystem, langName(lang)) + "\n\n" + triageTask
	// Duplicati e classificazione: risposta breve e strutturata, poco ragionamento.
	resp, err := s.Call(ctx, td.target, Request{System: system, Messages: []Message{{Role: RoleUser, Text: user}}, MaxTokens: 1500,
		Brief: true}, CallMeta{TenantID: tenantID, Actor: actor})
	if err != nil {
		return nil, err
	}
	var parsed triageParsed
	if resp.Stop != StopRefusal && parseJSONObject(masker.Unmask(resp.Message.Text), &parsed) == nil {
		applyTriageDuplicates(out, parsed, td.dups)
		applyTriageFields(out, parsed, td.fields)
		applyTriageLinks(out, parsed, td.links)
	}
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out.Status, err = s.StatusFor(ctx, tx)
		return err
	})
	return out, err
}

// triageData è ciò che la lettura con i permessi della persona trova per la classificazione.
type triageData struct {
	target  *Target
	masker  *masking.Masker
	dups    []*engine.Element
	links   []*engine.Element
	fields  []triageField
	typName string
}

// loadTriage cerca i simili e i campi ammessi del tipo, in sola lettura.
func (s *Service) loadTriage(ctx context.Context, tenantID string, actor engine.Actor, in TriageInput) (*triageData, error) {
	td := &triageData{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		if td.target, td.masker, err = s.cardTarget(ctx, tx, FeatureTriage); err != nil {
			return err
		}
		if td.typName, err = aisql.New(tx).ElementTypeName(ctx, in.Type); errors.Is(err, pgx.ErrNoRows) {
			return invalid("type", "ai.type_invalid", "tipo di elemento sconosciuto")
		} else if err != nil {
			return err
		}
		if td.dups, err = s.similar(ctx, tx, actor, []string{in.Type}, in.Title, in.Description, 8); err != nil {
			return err
		}
		if td.links, err = s.similar(ctx, tx, actor, []string{"logical_asset"}, in.Title, in.Description, 8); err != nil {
			return err
		}
		tf, err := s.o.Tools.Engine.TypeFields(ctx, tx, in.Type)
		if err != nil {
			return err
		}
		if in.Type == "business_request" {
			td.fields = append(td.fields, triageField{key: "driver", name: "Motivazione principale (driver)", options: driverOptions})
		}
		for _, f := range tf {
			if f.Archived || (f.DataType != "enum") || len(f.Options) == 0 {
				continue
			}
			opts := slices.DeleteFunc(slices.Clone(f.Options), func(o engine.OptionView) bool { return o.Archived })
			td.fields = append(td.fields, triageField{key: f.Key, name: f.Name, multi: f.Multi, options: opts})
		}
		td.fields, err = formFields(in.Fields, td.fields)
		return err
	})
	if err != nil {
		return nil, err
	}
	return td, nil
}

// triageUserPrompt compone i dati mascherati (nuovo elemento, simili, campi, collegamenti possibili).
func triageUserPrompt(td *triageData, in TriageInput) string {
	var sim, fl, ln strings.Builder
	for _, el := range td.dups {
		fmt.Fprintf(&sim, "- %s · %s · %s\n  %s\n", el.Key, el.State, clip.Runes(el.Title, 200), clip.Runes(strings.ReplaceAll(strings.TrimSpace(el.BodyText), "\n", " "), 300))
	}
	for _, f := range td.fields {
		names := make([]string, 0, len(f.options))
		for _, o := range f.options {
			names = append(names, o.Name)
		}
		multi := ""
		if f.multi {
			multi = " (più valori)"
		}
		fmt.Fprintf(&fl, "- %s · %s%s: %s\n", f.key, f.name, multi, strings.Join(names, ", "))
	}
	for _, el := range td.links {
		fmt.Fprintf(&ln, "- %s · %s · %s\n", el.Key, el.TypeName, clip.Runes(el.Title, 200))
	}
	or := func(b *strings.Builder) string {
		if b.Len() == 0 {
			return "nessuno"
		}
		return b.String()
	}
	masker := td.masker
	return tools.Data("nuovo elemento", masker.Mask(fmt.Sprintf("tipo: %s (%s)\ntitolo: %s\ndescrizione:\n%s", td.typName, in.Type, in.Title, in.Description))) + "\n\n" +
		tools.Data("similar", masker.Mask(or(&sim))) + "\n\n" + tools.Data("fields", masker.Mask(or(&fl))) + "\n\n" +
		tools.Data("collegamenti possibili", masker.Mask(or(&ln)))
}

// triageParsed è la risposta JSON del modello alla classificazione.
type triageParsed struct {
	Dups []struct {
		Element string `json:"element"`
		Reason  string `json:"reason"`
	} `json:"duplicates"`
	Fields []struct {
		Field  string `json:"field"`
		Value  any    `json:"value"`
		Reason string `json:"reason"`
	} `json:"fields"`
	Links []struct {
		Element string `json:"element"`
		Reason  string `json:"reason"`
	} `json:"links"`
}

// triageRefOf è il riferimento a un elemento, per i link dell'interfaccia.
func triageRefOf(el *engine.Element) tools.Ref {
	return tools.Ref{ID: el.ID, Key: el.Key, Title: el.Title, Type: el.TypeKey}
}

// findTriageElement cerca per chiave (senza badare alle maiuscole) fra gli elementi letti.
func findTriageElement(list []*engine.Element, key string) *engine.Element {
	for _, el := range list {
		if strings.EqualFold(el.Key, strings.TrimSpace(key)) {
			return el
		}
	}
	return nil
}

// applyTriageDuplicates tiene solo i duplicati che il modello cita fra quelli che Regia ha trovato.
func applyTriageDuplicates(out *TriageResult, parsed triageParsed, dups []*engine.Element) {
	for _, d := range parsed.Dups {
		el := findTriageElement(dups, d.Element)
		if el == nil || slices.ContainsFunc(out.Duplicates, func(x TriageDuplicate) bool { return x.ID == el.ID }) {
			out.Unverified++
			continue
		}
		out.Duplicates = append(out.Duplicates, TriageDuplicate{Ref: triageRefOf(el), State: el.State, Reason: clip.Runes(strings.TrimSpace(d.Reason), 300)})
	}
}

// applyTriageFields tiene solo i valori proposti che sono fra le opzioni ammesse del campo.
func applyTriageFields(out *TriageResult, parsed triageParsed, fields []triageField) {
	for _, pf := range parsed.Fields {
		i := slices.IndexFunc(fields, func(f triageField) bool { return strings.EqualFold(f.key, strings.TrimSpace(pf.Field)) })
		if i < 0 || slices.ContainsFunc(out.Fields, func(x TriageField) bool { return x.Key == fields[i].key }) {
			out.Unverified++
			continue
		}
		f := fields[i]
		var vals []string
		switch v := pf.Value.(type) {
		case string:
			vals = []string{v}
		case []any:
			for _, x := range v {
				vals = append(vals, fmt.Sprint(x))
			}
		}
		var ids, names []string
		for _, v := range vals {
			j := slices.IndexFunc(f.options, func(o engine.OptionView) bool {
				return strings.EqualFold(o.Name, strings.TrimSpace(v)) || strings.EqualFold(o.ID, strings.TrimSpace(v))
			})
			if j >= 0 && !slices.Contains(ids, f.options[j].ID) {
				ids, names = append(ids, f.options[j].ID), append(names, f.options[j].Name)
			}
		}
		if len(ids) == 0 {
			out.Unverified++
			continue
		}
		tfv := TriageField{Key: f.key, Name: f.name, Display: strings.Join(names, ", "), Reason: clip.Runes(strings.TrimSpace(pf.Reason), 300), Value: ids[0]}
		if f.multi {
			tfv.Value = ids
		}
		out.Fields = append(out.Fields, tfv)
	}
}

// applyTriageLinks tiene solo gli asset che il modello cita fra quelli che Regia ha trovato.
func applyTriageLinks(out *TriageResult, parsed triageParsed, links []*engine.Element) {
	for _, l := range parsed.Links {
		el := findTriageElement(links, l.Element)
		if el == nil || slices.ContainsFunc(out.Links, func(x TriageLink) bool { return x.ID == el.ID }) {
			out.Unverified++
			continue
		}
		out.Links = append(out.Links, TriageLink{Ref: triageRefOf(el), Reason: clip.Runes(strings.TrimSpace(l.Reason), 300)})
	}
}
