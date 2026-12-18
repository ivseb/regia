package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Il dossier: un dato dichiarato una volta (un campo del progetto, del work package, della
// richiesta o dell'impatto, oppure un dato dell'applicazione in sola lettura) che più questionari
// usano. Una domanda legata al dato (Question.Dossier):
//   - si precompila dal dato quando si apre la valutazione, con la fonte e la differenza visibili;
//   - lo compila, se il dato è vuoto, quando si risponde (la risposta non sovrascrive mai un dato);
//   - se il dato cambia dopo la conclusione, la valutazione che lo usava si segna «da rivedere»
//     (non si riapre da sola).
//
// Il dato di una domanda si risolve prima sul work package (o sull'impatto), poi sul progetto (o
// sulla richiesta): vale il primo elemento il cui tipo ha il campo.

// KindCatalog è il tipo di derivazione che accende voci di un catalogo di requisiti per riferimento.
const KindCatalog = "catalog"

const dossierAppPrefix = "applicazione."

// appDatum è un dato dell'applicazione leggibile da una domanda (sola lettura).
type appDatum struct {
	Key   string // chiave della domanda legata, «applicazione.criticita»
	Fact  string // fatto dell'applicazione da cui si legge
	Name  string // nome di sistema (si traduce con i18n.Name)
	Types []string
}

var appData = []appDatum{
	{"applicazione.criticita", "criticality", "Criticità dell'applicazione", []string{QSingle, QText}},
	{"applicazione.classificazione_dati", "data_classification", "Classificazione dei dati dell'applicazione", []string{QSingle, QMulti, QText}},
	{"applicazione.hosting", "hosting", "Hosting dell'applicazione", []string{QSingle, QText}},
	{"applicazione.funzione_critica", "critical_function", "Funzione critica supportata dall'applicazione", []string{QYesNo}},
}

func appDatumOf(key string) *appDatum {
	for i := range appData {
		if appData[i].Key == key {
			return &appData[i]
		}
	}
	return nil
}

// dossierQuestionTypes sono i tipi di domanda che si legano a un dato.
var dossierQuestionTypes = []string{QYesNo, QSingle, QMulti, QNumber, QDate, QText}

// dossierShapeProblem controlla la forma del legame senza il database: la chiave e il tipo di domanda.
func dossierShapeProblem(q Question) string {
	if strings.HasPrefix(q.Dossier, dossierAppPrefix) {
		d := appDatumOf(q.Dossier)
		if d == nil {
			names := make([]string, len(appData))
			for i, a := range appData {
				names[i] = a.Key
			}
			return fmt.Sprintf("dato dell'applicazione %q sconosciuto (%s)", q.Dossier, strings.Join(names, ", "))
		}
		if !slices.Contains(d.Types, q.Type) {
			return fmt.Sprintf("il dato %s si lega a una domanda di tipo %s", q.Dossier, strings.Join(d.Types, " o "))
		}
		return ""
	}
	if !keyRe.MatchString(q.Dossier) {
		return fmt.Sprintf("chiave di campo %q non valida (minuscole, cifre e _)", q.Dossier)
	}
	if !slices.Contains(dossierQuestionTypes, q.Type) {
		return fmt.Sprintf("una domanda di tipo %s non si lega a un dato del dossier (%s)", q.Type, strings.Join(dossierQuestionTypes, ", "))
	}
	return ""
}

// dossierTypes sono i tipi d'elemento che portano i campi del dossier.
// dossierKindOf: il nome con cui l'API chiama la fonte di un dato (project, work_package, request, impact).
var dossierKindOf = map[string]string{ProjectType: "project", WorkPackageType: "work_package", RequestType: "request", ImpactType: "impact"}

var dossierTypes = []string{ProjectType, WorkPackageType, RequestType, ImpactType}

// optionFor trova l'opzione del campo che corrisponde a un'opzione della domanda (per valore o etichetta).
func optionFor(c engine.FieldChoice, o Option) (string, bool) {
	for _, fo := range c.Options {
		if strings.EqualFold(fo, o.Value) || strings.EqualFold(fo, o.Label) {
			return fo, true
		}
	}
	return "", false
}

// dossierCompatible dice se la domanda si lega al campo: sì/no con un booleano, scelta con un
// elenco che ha le stesse opzioni per nome, numero con un numero, data con una data, testo con un testo.
// Restituisce il motivo se non vanno d'accordo.
func dossierCompatible(q *Question, c engine.FieldChoice) string {
	choice := func(multi bool) string {
		if c.DataType != "enum" || c.Multi != multi {
			if multi {
				return fmt.Sprintf("il campo «%s» non è un elenco a più valori", c.Name)
			}
			return fmt.Sprintf("il campo «%s» non è un elenco a valore singolo", c.Name)
		}
		for _, o := range q.Options {
			if _, ok := optionFor(c, o); !ok {
				return fmt.Sprintf("l'opzione «%s» della domanda non esiste nel campo «%s»", o.Label, c.Name)
			}
		}
		return ""
	}
	switch q.Type {
	case QYesNo:
		if c.DataType != "boolean" || c.Multi {
			return fmt.Sprintf("il campo «%s» non è un sì/no", c.Name)
		}
	case QSingle:
		if c.DataType == "string" || c.DataType == "text" {
			if c.Multi {
				return fmt.Sprintf("il campo «%s» ha più valori", c.Name)
			}
			return ""
		}
		return choice(false)
	case QMulti:
		return choice(true)
	case QNumber:
		if (c.DataType != "integer" && c.DataType != "decimal") || c.Multi {
			return fmt.Sprintf("il campo «%s» non è un numero", c.Name)
		}
	case QDate:
		if c.DataType != "date" || c.Multi {
			return fmt.Sprintf("il campo «%s» non è una data", c.Name)
		}
	case QText:
		if (c.DataType != "string" && c.DataType != "text") || c.Multi {
			return fmt.Sprintf("il campo «%s» non è un testo", c.Name)
		}
	default:
		return "questo tipo di domanda non si lega a un dato del dossier"
	}
	return ""
}

// dossierFieldsByType legge i campi del dossier dei quattro tipi d'elemento (i tipi che il tenant non ha si saltano).
func (s *Service) dossierFieldsByType(ctx context.Context, tx pgx.Tx) (map[string]map[string]engine.FieldChoice, error) {
	out := map[string]map[string]engine.FieldChoice{}
	for _, tk := range dossierTypes {
		m, err := s.eng.FieldChoices(ctx, tx, tk)
		var ve *engine.ValidationError
		if errors.Is(err, engine.ErrNotFound) || (errors.As(err, &ve) && ve.Code == "validation.not_found") {
			continue // il tipo non c'è in questa organizzazione (modulo non attivo)
		}
		if err != nil {
			return nil, err
		}
		out[tk] = m
	}
	return out, nil
}

// DossierField è un dato a cui si può legare una domanda, per l'editor dei modelli.
type DossierField struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	Source   string   `json:"source"`    // project | work_package | request | impact | application
	DataType string   `json:"data_type"` // boolean, enum, integer, ... (come i campi); per l'applicazione il tipo di domanda
	Multi    bool     `json:"multi,omitempty"`
	Options  []string `json:"options,omitempty"`
	ReadOnly bool     `json:"read_only,omitempty"`
	Types    []string `json:"question_types"` // i tipi di domanda che si legano a questo dato
}

// questionTypesFor elenca i tipi di domanda che si legano al campo.
func questionTypesFor(c engine.FieldChoice) []string {
	var out []string
	for _, qt := range []string{QYesNo, QSingle, QMulti, QNumber, QDate, QText} {
		q := Question{Type: qt}
		if qt == QSingle || qt == QMulti {
			for _, o := range c.Options {
				q.Options = append(q.Options, Option{Value: o, Label: o})
			}
		}
		if dossierCompatible(&q, c) == "" {
			out = append(out, qt)
		}
	}
	return out
}

// DossierFields elenca i dati a cui si può legare una domanda: i campi del progetto, del work
// package, della richiesta e dell'impatto, e i dati dell'applicazione (sola lettura).
func (s *Service) DossierFields(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]DossierField, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	byType, err := s.dossierFieldsByType(ctx, tx)
	if err != nil {
		return nil, err
	}
	lang := i18n.Lang(ctx)
	out := []DossierField{}
	for _, tk := range dossierTypes {
		fields := byType[tk]
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			c := fields[k]
			types := questionTypesFor(c)
			if len(types) == 0 {
				continue
			}
			out = append(out, DossierField{Key: k, Name: c.Name, Source: dossierKindOf[tk], DataType: c.DataType, Multi: c.Multi, Options: c.Options, Types: types})
		}
	}
	for _, a := range appData {
		out = append(out, DossierField{Key: a.Key, Name: i18n.Name(lang, a.Name), Source: "application", DataType: "application", ReadOnly: true, Types: a.Types})
	}
	return out, nil
}

// dossierProblems controlla le domande legate a un dato contro la configurazione del tenant: il
// campo esiste su almeno uno dei quattro tipi e va d'accordo col tipo di domanda. Le regole che
// accendono il catalogo si controllano a parte (catalogProblems).
func (s *Service) dossierProblems(ctx context.Context, tx pgx.Tx, d *Definition) ([]Problem, error) {
	var ps []Problem
	var byType map[string]map[string]engine.FieldChoice
	for si, sec := range d.Sections {
		for qi := range sec.Questions {
			q := &sec.Questions[qi]
			if q.Dossier == "" || dossierShapeProblem(*q) != "" || strings.HasPrefix(q.Dossier, dossierAppPrefix) {
				continue
			}
			if byType == nil {
				var err error
				if byType, err = s.dossierFieldsByType(ctx, tx); err != nil {
					return nil, err
				}
			}
			path := fmt.Sprintf("sections[%d].questions[%d].dossier", si, qi)
			found := false
			for _, tk := range dossierTypes {
				c, ok := byType[tk][q.Dossier]
				if !ok {
					continue
				}
				found = true
				if msg := dossierCompatible(q, c); msg != "" {
					ps = append(ps, Problem{"error", path, msg})
				}
			}
			if !found {
				ps = append(ps, Problem{"error", path, fmt.Sprintf("il campo %q non esiste né sul progetto, né sul work package, né sulla richiesta, né sull'impatto", q.Dossier)})
			}
		}
	}
	return ps, nil
}

// ---------------------------------------------------------------------------
// Risoluzione del dato per una valutazione

// dossierTarget è un elemento da cui una valutazione può leggere un dato.
type dossierTarget struct {
	Kind   string // project | work_package | request | impact | application
	El     *engine.Element
	Facts  engine.Facts
	Fields map[string]engine.FieldChoice // i campi del tipo (nil per l'applicazione)
}

func (d *Definition) hasDossier() bool {
	for _, s := range d.Sections {
		for _, q := range s.Questions {
			if q.Dossier != "" {
				return true
			}
		}
	}
	return false
}

// dossierTargets carica gli elementi da cui leggere i dati: prima il work package (o l'impatto),
// poi il progetto (o la richiesta), infine l'applicazione che il work package (o l'impatto) tocca.
func (s *Service) dossierTargets(ctx context.Context, tx pgx.Tx, r *reviewRow) ([]dossierTarget, error) {
	sys := reader("")
	var out []dossierTarget
	add := func(kind, id string) error {
		el, err := s.eng.Get(ctx, tx, sys, id)
		if errors.Is(err, engine.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		f, err := s.eng.ElementFacts(ctx, tx, el)
		if err != nil {
			return err
		}
		t := dossierTarget{Kind: kind, El: el, Facts: f}
		if kind != "application" {
			if t.Fields, err = s.eng.FieldChoices(ctx, tx, el.TypeKey); err != nil && !errors.Is(err, engine.ErrNotFound) {
				return err
			}
		}
		out = append(out, t)
		return nil
	}
	mainKind, subKind := "request", "impact"
	if r.OnProject {
		mainKind, subKind = "project", "work_package"
	}
	if r.ImpactID != nil {
		if err := add(subKind, *r.ImpactID); err != nil {
			return nil, err
		}
	}
	if err := add(mainKind, r.RequestID); err != nil {
		return nil, err
	}
	if r.ImpactID != nil {
		var appID *string
		q := `select application_id::text from ext_impact where element_id = $1`
		if r.OnProject {
			q = `select application_id::text from ext_work_package where element_id = $1`
		}
		if err := tx.QueryRow(ctx, q, *r.ImpactID).Scan(&appID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if appID != nil {
			if err := add("application", *appID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// DossierEntry è il dato a cui è legata una domanda, per la pagina della valutazione.
type DossierEntry struct {
	Key      string `json:"key"`    // il dato (chiave del campo o «applicazione.…»)
	Name     string `json:"name"`   // nome leggibile del dato
	Source   string `json:"source"` // project | work_package | request | impact | application | none
	Ref      *Ref   `json:"ref,omitempty"`
	Value    any    `json:"value"` // il dato come risposta della domanda (nil se vuoto)
	Empty    bool   `json:"empty"`
	Writable bool   `json:"writable"`
	// Differs: la risposta corrente è diversa dal dato («il progetto dice no»).
	Differs bool `json:"differs"`
	// Fill: la risposta è vuota (o ancora quella precompilata e il dato è cambiato) e il dato c'è: si può precompilare.
	Fill bool `json:"fill"`
}

// dossierOwner sceglie l'elemento che ha il campo: il primo tra work package (impatto) e progetto (richiesta).
func dossierOwner(ts []dossierTarget, key string) *dossierTarget {
	for i := range ts {
		if ts[i].Kind == "application" {
			continue
		}
		if _, ok := ts[i].Fields[key]; ok {
			return &ts[i]
		}
	}
	return nil
}

func dossierTargetOf(ts []dossierTarget, kind string) *dossierTarget {
	for i := range ts {
		if ts[i].Kind == kind {
			return &ts[i]
		}
	}
	return nil
}

// resolveDossier calcola per ogni domanda legata a un dato la fonte, il valore e la differenza.
func resolveDossier(d *Definition, ts []dossierTarget, answers map[string]storedAnswer) map[string]DossierEntry {
	out := map[string]DossierEntry{}
	for _, sec := range d.Sections {
		for i := range sec.Questions {
			q := &sec.Questions[i]
			if q.Dossier == "" {
				continue
			}
			e := DossierEntry{Key: q.Dossier, Source: "none", Empty: true}
			var t *dossierTarget
			var fact string
			if a := appDatumOf(q.Dossier); a != nil {
				e.Name = a.Name
				t, fact = dossierTargetOf(ts, "application"), a.Fact
			} else {
				e.Name = q.Dossier
				if t = dossierOwner(ts, q.Dossier); t != nil {
					e.Name, e.Writable = t.Fields[q.Dossier].Name, true
				}
				fact = strings.ToLower(q.Dossier)
			}
			if t != nil {
				e.Source = t.Kind
				e.Ref = &Ref{ID: t.El.ID, Key: t.El.Key, Title: t.El.Title}
				e.Value = q.prefill(t.Facts[fact])
				e.Empty = e.Value == nil
			}
			cur, has := answers[q.Key]
			switch {
			case !e.Empty && (!has || cur.V == nil):
				e.Fill = true
			case !e.Empty && !jsonEqual(cur.V, e.Value):
				e.Differs = true
				e.Fill = cur.Src == "prefill"
			}
			out[q.Key] = e
		}
	}
	return out
}

// dossierPrefill: le risposte da precompilare dal dato (domande senza risposta, o con la risposta
// ancora precompilata che il dato ha cambiato).
func (s *Service) dossierPrefill(ctx context.Context, tx pgx.Tx, r *reviewRow, def *Definition) (map[string]any, error) {
	if !def.hasDossier() {
		return nil, nil
	}
	ts, err := s.dossierTargets(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	pre := map[string]any{}
	for k, e := range resolveDossier(def, ts, r.Answers) {
		if e.Fill && e.Value != nil {
			pre[k] = e.Value
		}
	}
	return pre, nil
}

// RefreshDossier rilegge i dati del dossier e precompila le domande ancora vuote. Lo chiama la
// pagina quando si apre il questionario in compilazione.
func (s *Service) RefreshDossier(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return nil, err
	}
	pre, err := s.dossierPrefill(ctx, tx, r, def)
	if err != nil {
		return nil, err
	}
	// Solo le domande che l'attore può compilare (le altre restano com'erano).
	vals := map[string]any{}
	for k, v := range pre {
		_, sec := def.question(k)
		if sec != nil && p.canAnswer(r.Stage, sec.Key, sec.FilledBy == "team") {
			vals[k] = v
		}
	}
	if len(vals) > 0 {
		facts, err := s.contextFacts(ctx, tx, r)
		if err != nil {
			return nil, err
		}
		if err := s.writeAnswers(ctx, tx, engine.Actor{}, r, def, facts, vals, "prefill"); err != nil {
			return nil, err
		}
	}
	return s.View(ctx, tx, actor, el.ID)
}

// answerToField converte la risposta nel valore del campo (le scelte per nome di opzione).
func answerToField(q *Question, c engine.FieldChoice, v any) (any, bool) {
	switch q.Type {
	case QYesNo:
		b, ok := v.(bool)
		return b, ok
	case QSingle:
		s, ok := v.(string)
		if !ok {
			return nil, false
		}
		if c.DataType != "enum" {
			return s, true
		}
		for _, o := range q.Options {
			if o.Value == s {
				name, ok := optionFor(c, o)
				return name, ok
			}
		}
	case QMulti:
		var out []any
		for _, x := range stringsOf(v) {
			for _, o := range q.Options {
				if o.Value == x {
					if name, ok := optionFor(c, o); ok {
						out = append(out, name)
					}
				}
			}
		}
		return out, len(out) > 0
	case QNumber:
		n, ok := v.(float64)
		return n, ok
	case QDate, QText:
		s, ok := v.(string)
		return s, ok && s != ""
	}
	return nil, false
}

// dossierWrite compila il dato dell'elemento dalle risposte appena date, ma solo se il dato è
// vuoto: un dato già dichiarato non si sovrascrive mai (la differenza resta visibile nella
// valutazione). Si scrive a nome della valutazione («valutazione VAL-12»).
func (s *Service) dossierWrite(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, def *Definition, changed map[string]any) error {
	var qs []*Question
	for k := range changed {
		if q, _ := def.question(k); q != nil && q.Dossier != "" && !strings.HasPrefix(q.Dossier, dossierAppPrefix) {
			qs = append(qs, q)
		}
	}
	if len(qs) == 0 {
		return nil
	}
	ts, err := s.dossierTargets(ctx, tx, r)
	if err != nil {
		return err
	}
	slices.SortFunc(qs, func(a, b *Question) int { return strings.Compare(a.Key, b.Key) })
	byTarget := map[string]map[string]any{}
	var order []string
	names := map[string][]string{}
	for _, q := range qs {
		t := dossierOwner(ts, q.Dossier)
		if t == nil || len(t.Facts[strings.ToLower(q.Dossier)]) > 0 {
			continue // il campo non c'è, o il dato c'è già: non si sovrascrive
		}
		v, ok := answerToField(q, t.Fields[q.Dossier], changed[q.Key])
		if !ok {
			continue
		}
		if byTarget[t.El.ID] == nil {
			byTarget[t.El.ID] = map[string]any{}
			order = append(order, t.El.ID)
		}
		byTarget[t.El.ID][q.Dossier] = v
		names[t.El.ID] = append(names[t.El.ID], t.Fields[q.Dossier].Name)
	}
	for _, id := range order {
		written, err := s.eng.SetFieldsBySystem(ctx, tx, actor, id, byTarget[id], "valutazione "+r.Key)
		if err != nil {
			return err
		}
		if len(written) == 0 {
			continue
		}
		if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "review", "dossier_written",
			map[string]any{"fields": names[id], "element": id}, nil); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// «Da rivedere»

// RevisitReason è un dato cambiato dopo la conclusione che la valutazione usava.
type RevisitReason struct {
	Key      string    `json:"key"`      // il dato
	Name     string    `json:"name"`     // nome leggibile del dato
	Question string    `json:"question"` // la domanda della valutazione che lo usa
	Element  string    `json:"element"`  // chiave dell'elemento che lo porta (PRJ-5, WP-3, PAG-GW)
	Before   any       `json:"before"`   // prima, come risposta della domanda
	After    any       `json:"after"`    // dopo
	At       time.Time `json:"at"`
}

// Revisit è lo stato «da rivedere» di una valutazione conclusa.
type Revisit struct {
	At      time.Time       `json:"at"`
	Reasons []RevisitReason `json:"reasons"`
}

func (s *Service) concludedFor(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]string, error) {
	rows, err := tx.Query(ctx, `select x.element_id::text from ext_review x
		where x.stage = 'concluded' and x.superseded_by is null and (`+where+`) order by x.element_id`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// onFieldsChanged segna «da rivedere» le valutazioni concluse che usavano un dato cambiato
// (aggancio engine.OnFieldsChanged). Esclusa la valutazione che ha scritto il dato; non conta
// nemmeno un cambio che porta il dato d'accordo con la risposta già data.
func (s *Service) onFieldsChanged(ctx context.Context, tx pgx.Tx, ev engine.FieldsChangedEvent) error {
	if ev.Element == nil || !slices.Contains(dossierTypes, ev.Element.TypeKey) || len(ev.Changed) == 0 {
		return nil
	}
	ids, err := s.concludedFor(ctx, tx, `x.project_id = $1 or x.work_package_id = $1 or x.request_id = $1 or x.impact_id = $1`, ev.Element.ID)
	if err != nil || len(ids) == 0 {
		return err
	}
	var after, before engine.Facts
	var evFields map[string]engine.FieldChoice
	subFields := map[string]map[string]engine.FieldChoice{}
	for _, id := range ids {
		r, err := s.loadReview(ctx, tx, id, false)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if ev.Origin == "valutazione "+r.Key {
			continue
		}
		def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
		if err != nil {
			return err
		}
		var reasons []RevisitReason
		for _, sec := range def.Sections {
			for i := range sec.Questions {
				q := &sec.Questions[i]
				if q.Dossier == "" || strings.HasPrefix(q.Dossier, dossierAppPrefix) || !slices.Contains(ev.Changed, q.Dossier) {
					continue
				}
				cur, has := r.Answers[q.Key]
				if !has || cur.V == nil {
					continue
				}
				// Il dato è di questo elemento solo se l'elemento sotto non ha lo stesso campo.
				if r.ImpactID != nil && ev.Element.ID != *r.ImpactID {
					subType := ImpactType
					if r.OnProject {
						subType = WorkPackageType
					}
					m, ok := subFields[subType]
					if !ok {
						if m, err = s.eng.FieldChoices(ctx, tx, subType); err != nil && !errors.Is(err, engine.ErrNotFound) {
							return err
						}
						subFields[subType] = m
					}
					if _, shadowed := m[q.Dossier]; shadowed {
						continue
					}
				}
				if after == nil {
					if after, err = s.eng.ElementFacts(ctx, tx, ev.Element); err != nil {
						return err
					}
					old := *ev.Element
					old.Fields = ev.Before
					if before, err = s.eng.ElementFacts(ctx, tx, &old); err != nil {
						return err
					}
				}
				fact := strings.ToLower(q.Dossier)
				was, now := q.prefill(before[fact]), q.prefill(after[fact])
				if jsonEqual(was, now) || (now != nil && jsonEqual(now, cur.V)) {
					continue
				}
				name := q.Dossier
				if evFields == nil {
					if evFields, err = s.eng.FieldChoices(ctx, tx, ev.Element.TypeKey); err != nil && !errors.Is(err, engine.ErrNotFound) {
						return err
					}
				}
				if c, ok := evFields[q.Dossier]; ok {
					name = c.Name
				}
				reasons = append(reasons, RevisitReason{Key: q.Dossier, Name: name, Question: q.Key, Element: ev.Element.Key, Before: was, After: now, At: time.Now().UTC()})
			}
		}
		if err := s.markRevisit(ctx, tx, ev.Actor, r, reasons); err != nil {
			return err
		}
	}
	return nil
}

// onApplicationChanged: lo stesso per i dati dell'applicazione (criticità, classificazione dei
// dati, hosting, funzione critica) letti dalle domande «applicazione.…».
func (s *Service) onApplicationChanged(ctx context.Context, tx pgx.Tx, ev engine.ApplicationChangedEvent) error {
	ids, err := s.concludedFor(ctx, tx, `exists (select 1 from ext_work_package w where w.element_id = x.work_package_id and w.application_id = $1)
		or exists (select 1 from ext_impact i where i.element_id = x.impact_id and i.application_id = $1)`, ev.ApplicationID)
	if err != nil || len(ids) == 0 {
		return err
	}
	for _, id := range ids {
		r, err := s.loadReview(ctx, tx, id, false)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
		if err != nil {
			return err
		}
		var reasons []RevisitReason
		for _, sec := range def.Sections {
			for i := range sec.Questions {
				q := &sec.Questions[i]
				a := appDatumOf(q.Dossier)
				if a == nil || !slices.Contains(ev.Changed, a.Fact) {
					continue
				}
				cur, has := r.Answers[q.Key]
				if !has || cur.V == nil {
					continue
				}
				was, now := q.prefill(ev.Before[a.Fact]), q.prefill(ev.After[a.Fact])
				if jsonEqual(was, now) || (now != nil && jsonEqual(now, cur.V)) {
					continue
				}
				reasons = append(reasons, RevisitReason{Key: q.Dossier, Name: a.Name, Question: q.Key, Element: ev.ApplicationKey, Before: was, After: now, At: time.Now().UTC()})
			}
		}
		if err := s.markRevisit(ctx, tx, ev.Actor, r, reasons); err != nil {
			return err
		}
	}
	return nil
}

// markRevisit segna la valutazione «da rivedere» aggiungendo i motivi (un dato già segnalato tiene il
// «prima» originale). Senza motivi non fa niente.
func (s *Service) markRevisit(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, reasons []RevisitReason) error {
	if len(reasons) == 0 {
		return nil
	}
	var raw []byte
	if err := tx.QueryRow(ctx, "select revisit_reason from ext_review where element_id = $1 for update", r.ID).Scan(&raw); err != nil {
		return err
	}
	var cur []RevisitReason
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &cur)
	}
	for _, n := range reasons {
		merged := false
		for i := range cur {
			if cur[i].Key == n.Key && cur[i].Question == n.Question {
				cur[i].After, cur[i].At, cur[i].Element = n.After, n.At, n.Element
				merged = true
			}
		}
		if !merged {
			cur = append(cur, n)
		}
	}
	out, _ := json.Marshal(cur)
	if _, err := tx.Exec(ctx, `update ext_review set revisit_at = coalesce(revisit_at, now()), revisit_reason = $2 where element_id = $1`, r.ID, out); err != nil {
		return err
	}
	keys := make([]string, len(reasons))
	for i, x := range reasons {
		keys[i] = x.Key
	}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "review", "revisit", map[string]any{"data": keys}, nil); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "review.revisit", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"data": keys}})
}

// revisitOf legge il «da rivedere» della valutazione (nil se non c'è).
func revisitOf(ctx context.Context, tx pgx.Tx, reviewID string) (*Revisit, error) {
	var at *time.Time
	var raw []byte
	if err := tx.QueryRow(ctx, "select revisit_at, revisit_reason from ext_review where element_id = $1", reviewID).Scan(&at, &raw); err != nil {
		return nil, err
	}
	if at == nil {
		return nil, nil
	}
	rv := &Revisit{At: *at, Reasons: []RevisitReason{}}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &rv.Reasons); err != nil {
			return nil, err
		}
	}
	return rv, nil
}

// ClearRevisit toglie il segno «da rivedere» con una nota (obbligatoria): il dato cambiato non
// cambia la valutazione. Lo fa il team della valutazione, chi la avvia, o chi amministra
// d'ufficio con la motivazione. Per rifare la valutazione si apre una nuova dello stesso tipo.
func (s *Service) ClearRevisit(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	if !(p.team || p.lead || p.owner || p.admin) {
		return nil, engine.ErrForbidden
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, engine.Required("note", "scrivi perché la valutazione resta valida")
	}
	if len(note) > 10000 {
		return nil, engine.InvalidCode("validation.reviews.note_too_long", "note", "motivazione troppo lunga")
	}
	rv, err := revisitOf(ctx, tx, r.ID)
	if err != nil {
		return nil, err
	}
	if rv == nil {
		return nil, engine.InvalidCode("validation.reviews.revisit_none", "review", "la valutazione non è segnata da rivedere")
	}
	if !(p.team || p.lead || p.owner) {
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.revisit_clear", true, note, true); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `update ext_review set revisit_at = null, revisit_cleared_at = now(), revisit_cleared_by = $2, revisit_cleared_note = $3
		where element_id = $1`, r.ID, sqlval.Nullable(actor.MemberID), note); err != nil {
		return nil, err
	}
	keys := make([]string, len(rv.Reasons))
	for i, x := range rv.Reasons {
		keys[i] = x.Key
	}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "review", "revisit_cleared", map[string]any{"note": note, "data": keys}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "review.revisit_clear", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"data": keys, "note": note}}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// revisitFacts: valutazioni concluse segnate «da rivedere» di un progetto, un work package, una
// richiesta o un impatto.
func (s *Service) revisitFacts(ctx context.Context, tx pgx.Tx, col, id string, f engine.Facts) error {
	var n int
	if err := tx.QueryRow(ctx, `select count(*)::int from ext_review where `+col+` = $1 and stage = 'concluded'
		and superseded_by is null and revisit_at is not null`, id).Scan(&n); err != nil {
		return err
	}
	f.Set("assessments_to_review", n)
	return nil
}
