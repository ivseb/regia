package reviews

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/i18n"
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

const dossierAppPrefix = "application."

// appDatum è un dato dell'applicazione leggibile da una domanda (sola lettura).
type appDatum struct {
	Key   string // chiave della domanda legata, «application.criticality»
	Fact  string // fatto dell'applicazione da cui si legge
	Name  string // nome di sistema (si traduce con i18n.Name)
	Types []string
}

var appData = []appDatum{
	{"application.criticality", "criticality", "Criticità dell'applicazione", []string{QSingle, QText}},
	{"application.data_classification", "data_classification", "Classificazione dei dati dell'applicazione", []string{QSingle, QMulti, QText}},
	{"application.hosting", "hosting", "Hosting dell'applicazione", []string{QSingle, QText}},
	{"application.critical_function", "critical_function", "Funzione critica supportata dall'applicazione", []string{QYesNo}},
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
		return dossierChoiceCompatible(q, c, false)
	case QMulti:
		return dossierChoiceCompatible(q, c, true)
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

// dossierChoiceCompatible dice se una domanda a scelta si lega a un campo elenco (singolo o multiplo) che ha le sue stesse opzioni per nome.
func dossierChoiceCompatible(q *Question, c engine.FieldChoice, multi bool) string {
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
		var err error
		if r.OnProject {
			appID, err = reviewsql.New(tx).WorkPackageApplicationID(ctx, *r.ImpactID)
		} else {
			var id string
			id, err = reviewsql.New(tx).ImpactApplicationID(ctx, *r.ImpactID)
			appID = &id
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil && appID != nil {
			if err := add("application", *appID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// DossierEntry è il dato a cui è legata una domanda, per la pagina della valutazione.
type DossierEntry struct {
	Key      string `json:"key"`    // il dato (chiave del campo o «application.…»)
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
	// Risposte per chiave di domanda: le domande le definisce chi configura il modello.
	pre := map[string]any{}
	for k, e := range resolveDossier(def, ts, r.Answers) {
		if e.Fill && e.Value != nil {
			pre[k] = e.Value
		}
	}
	return pre, nil
}
