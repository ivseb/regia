package reviews

import (
	"math"
	"regexp"
	"strings"

	"regia/internal/engine"
)

// Definition è il contenuto di una versione di un modello di questionario.
type Definition struct {
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Sections    []Section    `json:"sections"`
	Derivations []Derivation `json:"derivations,omitempty"`
	// Scoring: soglie sul punteggio che propongono l'esito (assente = nessun esito proposto).
	Scoring *Scoring `json:"scoring,omitempty"`
}

// Scoring decide l'esito proposto dalla percentuale di punteggio ottenuta.
type Scoring struct {
	Thresholds []Threshold `json:"thresholds"`
}

// Threshold: da Min (percentuale, inclusa) in su l'esito proposto è Outcome (la chiave di
// un esito del tipo di valutazione). Vale la soglia più alta raggiunta.
type Threshold struct {
	Min     float64 `json:"min"`
	Outcome string  `json:"outcome"`
}

// Section è una sezione, assegnabile a una persona.
type Section struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	VisibleWhen string `json:"visible_when,omitempty"`
	// FilledBy: chi compila la sezione. Vuoto = chi avvia il questionario e il team;
	// "team" = solo il team (e chi ha la sezione assegnata a mano).
	FilledBy  string     `json:"filled_by,omitempty"`
	Questions []Question `json:"questions"`
}

// Tipi di domanda.
const (
	QText       = "text"
	QSingle     = "single"
	QMulti      = "multi"
	QYesNo      = "yes_no"
	QNumber     = "number"
	QDate       = "date"
	QAttachment = "attachment"
	QScale      = "scale"  // numero intero tra Min e Max (default 1-5)
	QMatrix     = "matrix" // una scelta tra le colonne (Options) per ogni riga (Rows)
)

var questionTypes = []string{QText, QSingle, QMulti, QYesNo, QNumber, QDate, QAttachment, QScale, QMatrix}

// Question è una domanda tipizzata.
type Question struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	Help     string `json:"help,omitempty"`
	// VisibleWhen: condizione sulle risposte precedenti e sui fatti dell'elemento.
	VisibleWhen string `json:"visible_when,omitempty"`
	// Prefill: fatto dell'elemento da cui si precompila la risposta (es. data_classification).
	Prefill string `json:"prefill,omitempty"`
	// Dossier: dato del dossier a cui la domanda è legata (dossier.go): un campo del progetto o del
	// work package (la chiave del campo), oppure un dato dell'applicazione in sola lettura
	// («application.criticality», «application.data_classification», «application.hosting»,
	// «application.critical_function»). Si precompila dal dato, lo compila se è vuoto e la
	// valutazione conclusa che lo usava si segna «da rivedere» se il dato cambia.
	Dossier   string   `json:"dossier,omitempty"`
	Options   []Option `json:"options,omitempty"`   // scelta singola o multipla
	Multiline bool     `json:"multiline,omitempty"` // testo su più righe
	Min       *float64 `json:"min,omitempty"`       // numero
	Max       *float64 `json:"max,omitempty"`
	Unit      string   `json:"unit,omitempty"`
	// Matrice: le righe (le colonne sono le Options).
	Rows []Option `json:"rows,omitempty"`
	// Scala: etichette degli estremi; Reverse = più alto è peggio, per il punteggio.
	MinLabel string `json:"min_label,omitempty"`
	MaxLabel string `json:"max_label,omitempty"`
	Reverse  bool   `json:"reverse,omitempty"`
	// Punteggio: peso della domanda (default 1; 0 = non conta) e punti di sì e no.
	Weight   *float64 `json:"weight,omitempty"`
	YesScore *float64 `json:"yes_score,omitempty"`
	NoScore  *float64 `json:"no_score,omitempty"`
}

// Option è una scelta. Value è ciò che usano le condizioni (es. "data_classification: personali").
type Option struct {
	Value string   `json:"value"`
	Label string   `json:"label"`
	Score *float64 `json:"score,omitempty"` // punti della scelta
}

// Derivation è una regola di derivazione: risposta → prescrizione proposta.
type Derivation struct {
	Key      string `json:"key"`
	When     string `json:"when"`
	Text     string `json:"text"`
	Category string `json:"category,omitempty"`
	// Kind: "prescription" (default), "requirement" o "catalog" (voci del catalogo per riferimento,
	// senza testo). La prescrizione è proposta al team,
	// che la accetta o la scarta; il requisito è un «requisito proposto» che alla chiusura
	// della valutazione (esito favorevole o con prescrizioni) diventa un requisito vero del
	// modulo requisiti, senza passare dall'accettazione. Un requisito senza categoria
	// prende la categoria "Requisito".
	Kind string `json:"kind,omitempty"`
	// Solo per i requisiti: titolo (se manca si ricava dal testo), metodo di verifica
	// ("manual" con firma, default, oppure "evidence" con la chiave del controllo in Check).
	Title  string `json:"title,omitempty"`
	Method string `json:"method,omitempty"`
	Check  string `json:"check,omitempty"`
	// Solo per Kind "catalog": accende voci di un catalogo di requisiti per riferimento, senza
	// copiarne il testo. Catalog è la chiave del catalogo; Baselines le baseline da accendere
	// (tutte le loro voci) e Items le singole voci. Alla conclusione diventano requisiti con
	// origine catalogo, una volta sola anche se più regole accendono la stessa voce.
	Catalog   string   `json:"catalog,omitempty"`
	Baselines []string `json:"baselines,omitempty"`
	Items     []string `json:"items,omitempty"`
}

var keyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

var factRe = regexp.MustCompile(`^[\p{L}0-9_.]{1,80}$`)

// question cerca una domanda per chiave.
func (d *Definition) question(key string) (*Question, *Section) {
	for i := range d.Sections {
		for j := range d.Sections[i].Questions {
			if d.Sections[i].Questions[j].Key == key {
				return &d.Sections[i].Questions[j], &d.Sections[i]
			}
		}
	}
	return nil, nil
}

// missingOf: le obbligatorie senza risposta che spettano al team che valuta (team) oppure a chi compila. Chi compila non
// può rispondere a quelle del team: non gli impediscono di inviare, impediscono al team di dare l'esito.
func (d *Definition) missingOf(ev *Evaluation, team bool) []*Question {
	var out []*Question
	for _, key := range ev.Missing {
		if q, sec := d.question(key); q != nil && (sec.FilledBy == "team") == team {
			out = append(out, q)
		}
	}
	return out
}

// Evaluation è lo stato del questionario: cosa si vede, cosa manca, cosa propongono le regole.
type Evaluation struct {
	Sections map[string]SectionState `json:"sections"`
	Visible  map[string]bool         `json:"visible"` // domanda → visibile
	Total    int                     `json:"total"`   // domande visibili
	Answered int                     `json:"answered"`
	Required int                     `json:"required"` // obbligatorie visibili
	Missing  []string                `json:"missing"`  // obbligatorie visibili senza risposta
	Derived  []Derivation            `json:"derived"`  // prescrizioni proposte dalle risposte
	// Requisiti proposti dalle risposte (regole di tipo "requirement"): diventano requisiti
	// veri alla chiusura della valutazione.
	DerivedRequirements []Derivation `json:"derived_requirements"`
	// Voci del catalogo accese dalle risposte (regole di tipo "catalog").
	DerivedCatalog []Derivation `json:"derived_catalog"`
	FactsUsed      engine.Facts `json:"-"`
	// Punteggio: somma pesata dei punti delle domande visibili che ne hanno, sul massimo
	// ottenibile. Le domande visibili senza risposta valgono zero. Scored è falso se
	// nessuna domanda visibile ha punteggio.
	Scored   bool    `json:"scored"`
	Score    float64 `json:"score"`
	MaxScore float64 `json:"max_score"`
	Percent  float64 `json:"percent"`
	// Unscored conta le domande visibili che danno punti e sono senza risposta: finché ce ne sono il punteggio è provvisorio.
	Unscored int `json:"-"`
	// Proposed è l'esito proposto dalle soglie (vuoto se non ce n'è).
	Proposed string `json:"proposed_outcome,omitempty"`
}

// SectionState è l'avanzamento di una sezione.
type SectionState struct {
	Visible  bool `json:"visible"`
	Total    int  `json:"total"`
	Answered int  `json:"answered"`
	Missing  int  `json:"missing"`
}

// scaleRange restituisce gli estremi della scala (default 1-5).
func (q *Question) scaleRange() (float64, float64) {
	lo, hi := 1.0, 5.0
	if q.Min != nil {
		lo = *q.Min
	}
	if q.Max != nil {
		hi = *q.Max
	}
	return lo, hi
}

func pts(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func maxScore(opts []Option) (best float64, has bool) {
	for _, o := range opts {
		if o.Score != nil {
			if !has || *o.Score > best {
				best = *o.Score
			}
			has = true
		}
	}
	return best, has
}

// points restituisce i punti ottenuti con la risposta v (nil = nessuna) e il massimo
// ottenibile dalla domanda, prima del peso. Massimo 0 = la domanda non ha punteggio.
func (q *Question) points(v any) (got, max float64) {
	switch q.Type {
	case QYesNo:
		return q.pointsYesNo(v)
	case QSingle:
		return q.pointsSingle(v)
	case QMulti:
		return q.pointsMulti(v)
	case QScale:
		return q.pointsScale(v)
	case QMatrix:
		return q.pointsMatrix(v)
	}
	return got, max
}

// pointsYesNo dà i punti presi e il massimo di una domanda di questo tipo (0, 0 se non ha punti).
func (q *Question) pointsYesNo(v any) (got, max float64) {
	if q.YesScore == nil && q.NoScore == nil {
		return 0, 0
	}
	max = math.Max(0, math.Max(pts(q.YesScore), pts(q.NoScore)))
	if b, ok := v.(bool); ok {
		got = pts(q.NoScore)
		if b {
			got = pts(q.YesScore)
		}
	}
	return got, max
}

// pointsSingle dà i punti presi e il massimo di una domanda di questo tipo (0, 0 se non ha punti).
func (q *Question) pointsSingle(v any) (got, max float64) {
	best, has := maxScore(q.Options)
	if !has {
		return 0, 0
	}
	max = math.Max(0, best)
	if s, ok := v.(string); ok {
		for _, o := range q.Options {
			if o.Value == s {
				got = pts(o.Score)
			}
		}
	}
	return got, max
}

// pointsMulti dà i punti presi e il massimo di una domanda di questo tipo (0, 0 se non ha punti).
func (q *Question) pointsMulti(v any) (got, max float64) {
	_, has := maxScore(q.Options)
	if !has {
		return 0, 0
	}
	for _, o := range q.Options {
		max += math.Max(0, pts(o.Score))
	}
	for _, s := range stringsOf(v) {
		for _, o := range q.Options {
			if o.Value == s {
				got += pts(o.Score)
			}
		}
	}
	return got, max
}

// pointsScale dà i punti presi e il massimo di una domanda di questo tipo (0, 0 se non ha punti).
func (q *Question) pointsScale(v any) (got, max float64) {
	lo, hi := q.scaleRange()
	max = hi - lo
	if n, ok := v.(float64); ok {
		got = n - lo
		if q.Reverse {
			got = hi - n
		}
	}
	return got, max
}

// pointsMatrix dà i punti presi e il massimo di una domanda di questo tipo (0, 0 se non ha punti).
func (q *Question) pointsMatrix(v any) (got, max float64) {
	best, has := maxScore(q.Options)
	if !has || len(q.Rows) == 0 {
		return 0, 0
	}
	max = math.Max(0, best) * float64(len(q.Rows))
	if m, ok := v.(map[string]any); ok {
		for _, r := range q.Rows {
			c, _ := m[r.Value].(string)
			for _, o := range q.Options {
				if o.Value == c {
					got += pts(o.Score)
				}
			}
		}
	}
	return got, max
}

func stringsOf(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := []string{}
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// complete: una risposta c'è; per la matrice servono tutte le righe.
func (q *Question) complete(v any) bool {
	if v == nil {
		return false
	}
	if q.Type == QMatrix {
		m, _ := v.(map[string]any)
		return len(q.Rows) > 0 && len(m) >= len(q.Rows)
	}
	return true
}

// proposedOutcome sceglie l'esito della soglia più alta raggiunta.
func (sc *Scoring) proposedOutcome(percent float64) string {
	best, out := -1.0, ""
	for _, t := range sc.Thresholds {
		if percent >= t.Min && t.Min > best {
			best, out = t.Min, t.Outcome
		}
	}
	return out
}

func cond(src string) engine.Condition {
	c, err := engine.ParseCondition(src)
	if err != nil {
		// Le versioni pubblicate sono validate; per prudenza una condizione illeggibile non è mai vera.
		return engine.MustCondition("__condizione_non_valida: presente")
	}
	return c
}

// Evaluate valuta il questionario nell'ordine di compilazione: ogni condizione vede i
// fatti dell'elemento e le risposte visibili che vengono prima. Le risposte alle domande
// nascoste non contano (né per le condizioni né per le derivazioni). Se una domanda ha
// la stessa chiave di un fatto, vale la risposta.
func Evaluate(d *Definition, facts engine.Facts, answers map[string]any) *Evaluation {
	f := engine.Facts{}
	for k, v := range facts {
		f[k] = v
	}
	ev := &Evaluation{Sections: map[string]SectionState{}, Visible: map[string]bool{}, Missing: []string{}, Derived: []Derivation{}, DerivedRequirements: []Derivation{}, DerivedCatalog: []Derivation{}}
	for _, s := range d.Sections {
		st := SectionState{Visible: s.VisibleWhen == "" || cond(s.VisibleWhen).Eval(f)}
		for i := range s.Questions {
			evaluateQuestion(ev, &st, &s.Questions[i], f, answers)
		}
		ev.Sections[s.Key] = st
		ev.Total += st.Total
		ev.Answered += st.Answered
	}
	evaluateDerivations(d, f, ev)
	if ev.Scored && ev.MaxScore > 0 {
		ev.Percent = math.Round(ev.Score/ev.MaxScore*1000) / 10
		if d.Scoring != nil {
			ev.Proposed = d.Scoring.proposedOutcome(ev.Percent)
		}
	}
	ev.FactsUsed = f
	return ev
}

// evaluateQuestion valuta una domanda: se si vede, la conta, aggiunge i fatti della risposta, i punti pesati e le mancanze.
func evaluateQuestion(ev *Evaluation, st *SectionState, q *Question, f engine.Facts, answers map[string]any) {
	vis := st.Visible && (q.VisibleWhen == "" || cond(q.VisibleWhen).Eval(f))
	ev.Visible[q.Key] = vis
	if !vis {
		return // vale l'eventuale fatto omonimo, non la risposta nascosta
	}
	st.Total++
	v, ok := answers[q.Key]
	answered := ok && q.complete(v)
	if ok && v != nil {
		f.Set(q.Key, q.answerFacts(v)...)
	}
	if answered {
		st.Answered++
	}
	if got, max := q.points(v); max > 0 {
		w := 1.0
		if q.Weight != nil {
			w = *q.Weight
		}
		if w > 0 {
			ev.Scored = true
			ev.Score += w * got
			ev.MaxScore += w * max
			if !answered {
				ev.Unscored++
			}
		}
	}
	if q.Required && !answered {
		st.Missing++
		ev.Missing = append(ev.Missing, q.Key)
	}
	if q.Required {
		ev.Required++
	}
}

// evaluateDerivations raccoglie le regole di derivazione la cui condizione è vera, divise per tipo (prescrizione, requisito, catalogo).
func evaluateDerivations(d *Definition, f engine.Facts, ev *Evaluation) {
	for _, r := range d.Derivations {
		if cond(r.When).Eval(f) {
			if r.Kind == KindCatalog {
				ev.DerivedCatalog = append(ev.DerivedCatalog, r)
				continue
			}
			if r.Kind == "requirement" {
				if r.Category == "" {
					r.Category = "Requisito"
				}
				if r.Method == "" {
					r.Method = "manual"
				}
				ev.DerivedRequirements = append(ev.DerivedRequirements, r)
				continue
			}
			ev.Derived = append(ev.Derived, r)
		}
	}
}

// Highlights sono le domande da guardare con attenzione quando si compila (e quando si accetta
// una proposta dell'AI): «score» se la risposta cambia il punteggio, «rules» se una regola di
// derivazione la usa (genera prescrizioni o requisiti).
func (d *Definition) Highlights() map[string][]string {
	out := map[string][]string{}
	used := map[string]bool{}
	for _, r := range d.Derivations {
		for _, k := range cond(r.When).Keys() {
			used[strings.ToLower(k)] = true
		}
	}
	for _, s := range d.Sections {
		for i := range s.Questions {
			q := &s.Questions[i]
			w := 1.0
			if q.Weight != nil {
				w = *q.Weight
			}
			if _, max := q.points(nil); max > 0 && w > 0 {
				out[q.Key] = append(out[q.Key], "score")
			}
			if used[strings.ToLower(q.Key)] {
				out[q.Key] = append(out[q.Key], "rules")
			}
		}
	}
	return out
}
