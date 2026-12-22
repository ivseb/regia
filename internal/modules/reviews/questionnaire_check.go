package reviews

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"regia/internal/engine"
	"regia/internal/platform/strictjson"
)

// Problem è un errore della definizione, con il percorso per l'editor.
type Problem struct {
	Level string `json:"level"` // error | warning
	Path  string `json:"path"`
	Msg   string `json:"message"`
}

func hasErrors(ps []Problem) bool {
	return slices.ContainsFunc(ps, func(p Problem) bool { return p.Level == "error" })
}

// InvalidDefinition accompagna i problemi di validazione di un modello.
type InvalidDefinition struct{ Problems []Problem }

// Error riassume l'errore con il primo problema di livello «error» (percorso e messaggio); l'elenco completo,
// avvisi compresi, è in Problems.
func (e *InvalidDefinition) Error() string {
	for _, p := range e.Problems {
		if p.Level == "error" {
			return "modello di questionario non valido: " + p.Path + ": " + p.Msg
		}
	}
	return "modello di questionario non valido"
}

// DecodeDefinition legge una definizione JSON rifiutando i campi sconosciuti.
func DecodeDefinition(raw []byte) (*Definition, error) {
	d := &Definition{}
	if err := strictjson.Unmarshal(raw, d); err != nil {
		return nil, engine.InvalidValue("definition", "JSON non valido: %v", err)
	}
	return d, nil
}

// Validate controlla la definizione. Le condizioni possono usare i fatti dell'elemento e
// le risposte alle domande che vengono prima (l'ordine è quello di compilazione).
func (d *Definition) Validate() []Problem {
	vc := &defChecker{d: d, ps: []Problem{}, all: map[string]int{}}
	pos := 0
	for _, s := range d.Sections {
		for _, q := range s.Questions {
			if _, dup := vc.all[q.Key]; !dup {
				vc.all[q.Key] = pos
			}
			pos++
		}
	}
	if strings.TrimSpace(d.Name) == "" {
		vc.errf("name", "il nome del modello è obbligatorio")
	}
	if len(d.Sections) == 0 {
		vc.errf("sections", "serve almeno una sezione")
	}
	vc.checkSections()
	vc.checkDerivations()
	vc.checkScoring()
	return vc.ps
}

// defChecker raccoglie i problemi di una definizione mentre la si controlla, con la posizione di ogni domanda (le condizioni possono citare solo quelle che vengono prima).
type defChecker struct {
	d   *Definition
	ps  []Problem
	all map[string]int // chiave della domanda → posizione
}

func (vc *defChecker) errf(path, format string, args ...any) {
	vc.ps = append(vc.ps, Problem{"error", path, fmt.Sprintf(format, args...)})
}

func (vc *defChecker) warn(path, format string, args ...any) {
	vc.ps = append(vc.ps, Problem{"warning", path, fmt.Sprintf(format, args...)})
}

// cond controlla la sintassi e che le domande citate vengano prima di "at".
func (vc *defChecker) cond(path, src string, at int) {
	if strings.TrimSpace(src) == "" {
		return
	}
	c, err := engine.ParseCondition(src)
	if err != nil {
		vc.errf(path, "condizione non valida: %v", err)
		return
	}
	for _, k := range c.Keys() {
		if p, ok := vc.all[k]; ok && p >= at {
			vc.errf(path, "la condizione usa %q, una domanda che non viene prima di questa", k)
		}
	}
}

// checkSections controlla le sezioni e, una per una, le loro domande.
func (vc *defChecker) checkSections() {
	sections := map[string]bool{}
	seen := map[string]bool{}
	pos := 0
	for i, s := range vc.d.Sections {
		sp := fmt.Sprintf("sections[%d]", i)
		if !keyRe.MatchString(s.Key) {
			vc.errf(sp+".key", "chiave %q non valida (minuscole, cifre e _)", s.Key)
		} else if sections[s.Key] {
			vc.errf(sp+".key", "sezione %q ripetuta", s.Key)
		}
		sections[s.Key] = true
		if strings.TrimSpace(s.Title) == "" {
			vc.errf(sp+".title", "il titolo della sezione è obbligatorio")
		}
		vc.cond(sp+".visible_when", s.VisibleWhen, pos)
		if s.FilledBy != "" && s.FilledBy != "team" {
			vc.errf(sp+".filled_by", "valore %q non ammesso (vuoto o team)", s.FilledBy)
		}
		if len(s.Questions) == 0 {
			vc.errf(sp+".questions", "la sezione non ha domande")
		}
		for j, q := range s.Questions {
			qp := fmt.Sprintf("%s.questions[%d]", sp, j)
			vc.checkQuestion(qp, q, pos, seen)
			pos++
		}
	}
}

// checkQuestion controlla una domanda: identità, scelte, punteggi e limiti.
func (vc *defChecker) checkQuestion(qp string, q Question, pos int, seen map[string]bool) {
	if !keyRe.MatchString(q.Key) {
		vc.errf(qp+".key", "chiave %q non valida (minuscole, cifre e _)", q.Key)
	} else if seen[q.Key] {
		vc.errf(qp+".key", "domanda %q ripetuta: le chiavi valgono in tutto il modello", q.Key)
	}
	seen[q.Key] = true
	if strings.TrimSpace(q.Label) == "" {
		vc.errf(qp+".label", "il testo della domanda è obbligatorio")
	}
	if !slices.Contains(questionTypes, q.Type) {
		vc.errf(qp+".type", "tipo %q non ammesso (%s)", q.Type, strings.Join(questionTypes, ", "))
	}
	vc.cond(qp+".visible_when", q.VisibleWhen, pos)
	if q.Prefill != "" {
		if !factRe.MatchString(q.Prefill) {
			vc.errf(qp+".prefill", "nome di fatto %q non valido", q.Prefill)
		} else if q.Type == QAttachment {
			vc.errf(qp+".prefill", "un allegato non si precompila")
		}
	}
	if q.Dossier != "" {
		if msg := dossierShapeProblem(q); msg != "" {
			vc.errf(qp+".dossier", "%s", msg)
		} else if q.Prefill != "" {
			vc.errf(qp+".dossier", "una domanda si precompila da un fatto (prefill) oppure dal dossier, non da tutti e due")
		}
	}
	vc.checkChoices(qp, q)
	vc.checkQuestionScoring(qp, q)
}

// checkOptions controlla le voci di una scelta o di una riga: numero minimo, valori unici e senza caratteri vietati, etichette.
func (vc *defChecker) checkOptions(path string, opts []Option, min int, qType string) {
	if len(opts) < min {
		vc.errf(path, "servono almeno %d voci", min)
	}
	vals := map[string]bool{}
	for k, o := range opts {
		op := fmt.Sprintf("%s[%d]", path, k)
		v := strings.ToLower(strings.TrimSpace(o.Value))
		switch {
		case v == "":
			vc.errf(op+".value", "valore della scelta obbligatorio")
		case strings.ContainsAny(v, ",\":") || (qType == QMatrix && strings.Contains(v, ".")):
			vc.errf(op+".value", "il valore %q non può contenere virgole, punti, due punti o virgolette", o.Value)
		case vals[v]:
			vc.errf(op+".value", "valore %q ripetuto", o.Value)
		}
		vals[v] = true
		if strings.TrimSpace(o.Label) == "" {
			vc.errf(op+".label", "etichetta della scelta obbligatoria")
		}
	}
}

// checkChoices controlla scelte e righe secondo il tipo di domanda e avvisa di quelle che non contano.
func (vc *defChecker) checkChoices(qp string, q Question) {
	switch q.Type {
	case QSingle, QMulti:
		vc.checkOptions(qp+".options", q.Options, 2, q.Type)
	case QMatrix:
		vc.checkOptions(qp+".options", q.Options, 2, q.Type)
		vc.checkOptions(qp+".rows", q.Rows, 1, q.Type)
	default:
		if len(q.Options) > 0 {
			vc.warn(qp+".options", "le scelte contano solo per le domande a scelta e le matrici")
		}
	}
	if len(q.Rows) > 0 && q.Type != QMatrix {
		vc.warn(qp+".rows", "le righe contano solo per le matrici")
	}
}

// checkQuestionScoring controlla scala, peso, punti e limiti minimo e massimo di una domanda.
func (vc *defChecker) checkQuestionScoring(qp string, q Question) {
	if q.Type == QScale {
		lo, hi := q.scaleRange()
		if lo >= hi || hi-lo > 20 || lo != math.Trunc(lo) || hi != math.Trunc(hi) {
			vc.errf(qp+".min", "la scala va da un intero a un intero maggiore, al massimo 20 passi")
		}
	}
	if q.Weight != nil && (*q.Weight < 0 || *q.Weight > 100) {
		vc.errf(qp+".weight", "il peso va da 0 a 100")
	}
	for _, o := range append(append([]Option{}, q.Options...), q.Rows...) {
		if o.Score != nil && (*o.Score < -1000 || *o.Score > 1000) {
			vc.errf(qp+".options", "i punti di %q sono fuori misura", o.Value)
		}
	}
	vc.checkQuestionLimits(qp, q)
}

// checkQuestionLimits controlla che i punti di sì/no e i limiti minimo e massimo stiano su domande dove contano.
func (vc *defChecker) checkQuestionLimits(qp string, q Question) {
	if (q.YesScore != nil || q.NoScore != nil) && q.Type != QYesNo {
		vc.warn(qp+".yes_score", "i punti di sì e no contano solo per le domande sì/no")
	}
	if q.Min != nil && q.Max != nil && *q.Min > *q.Max {
		vc.errf(qp+".min", "il minimo è maggiore del massimo")
	}
	if (q.Min != nil || q.Max != nil) && q.Type != QNumber && q.Type != QScale {
		vc.warn(qp+".min", "minimo e massimo contano solo per numeri e scale")
	}
}

// checkDerivations controlla le regole che derivano prescrizioni, requisiti e voci di catalogo dalle risposte.
func (vc *defChecker) checkDerivations() {
	der := map[string]bool{}
	for i, r := range vc.d.Derivations {
		rp := fmt.Sprintf("derivations[%d]", i)
		if !keyRe.MatchString(r.Key) {
			vc.errf(rp+".key", "chiave %q non valida (minuscole, cifre e _)", r.Key)
		} else if der[r.Key] {
			vc.errf(rp+".key", "regola %q ripetuta", r.Key)
		}
		der[r.Key] = true
		if strings.TrimSpace(r.When) == "" {
			vc.errf(rp+".when", "la regola di derivazione ha bisogno di una condizione")
		}
		vc.cond(rp+".when", r.When, math.MaxInt)
		if r.Kind != "" && r.Kind != "prescription" && r.Kind != "requirement" && r.Kind != KindCatalog {
			vc.errf(rp+".kind", "tipo %q non ammesso (prescription, requirement o catalog)", r.Kind)
		}
		if r.Kind == KindCatalog {
			vc.checkCatalogDerivation(rp, r)
			continue
		}
		vc.checkTextDerivation(rp, r)
	}
}

// checkCatalogDerivation controlla una regola che accende baseline e voci del catalogo.
func (vc *defChecker) checkCatalogDerivation(rp string, r Derivation) {
	if !keyRe.MatchString(r.Catalog) {
		vc.errf(rp+".catalog", "indica la chiave del catalogo (minuscole, cifre e _)")
	}
	if len(r.Baselines)+len(r.Items) == 0 {
		vc.errf(rp+".items", "scegli almeno una baseline o una voce del catalogo da accendere")
	}
	if len(r.Baselines)+len(r.Items) > 200 {
		vc.errf(rp+".items", "troppe voci: al massimo 200 tra baseline e voci")
	}
	if strings.TrimSpace(r.Text) != "" || r.Title != "" || r.Method != "" || r.Check != "" || r.Category != "" {
		vc.errf(rp+".kind", "una regola che accende il catalogo non ha testo, titolo, metodo, controllo né categoria: li prende dal catalogo")
	}
}

// checkTextDerivation controlla una regola che genera una prescrizione o un requisito con il suo testo.
func (vc *defChecker) checkTextDerivation(rp string, r Derivation) {
	if r.Catalog != "" || len(r.Baselines) > 0 || len(r.Items) > 0 {
		vc.errf(rp+".catalog", "catalogo, baseline e voci valgono solo per le regole che accendono il catalogo")
	}
	if r.Kind != "requirement" && (r.Title != "" || r.Method != "" || r.Check != "") {
		vc.errf(rp+".kind", "titolo, metodo e controllo valgono solo per le regole che generano un requisito")
	}
	if r.Method != "" && r.Method != "manual" && r.Method != "evidence" {
		vc.errf(rp+".method", "metodo %q non ammesso (manual o evidence)", r.Method)
	}
	if r.Method == "evidence" && strings.TrimSpace(r.Check) == "" {
		vc.errf(rp+".check", "la verifica da evidenza ha bisogno della chiave del controllo")
	}
	if len(r.Title) > 140 {
		vc.errf(rp+".title", "titolo troppo lungo (massimo 140 caratteri)")
	}
	if t := strings.TrimSpace(r.Text); t == "" {
		vc.errf(rp+".text", "il testo della prescrizione o del requisito è obbligatorio")
	} else if len(t) > 10000 {
		vc.errf(rp+".text", "testo troppo lungo (massimo 10000 caratteri)")
	}
}

// checkScoring controlla le soglie del punteggio e avvisa se nessuna domanda ha punti.
func (vc *defChecker) checkScoring() {
	sc := vc.d.Scoring
	if sc == nil {
		return
	}
	if len(sc.Thresholds) == 0 {
		vc.errf("scoring.thresholds", "servono delle soglie")
	}
	mins := map[float64]bool{}
	low := false
	for i, t := range sc.Thresholds {
		tp := fmt.Sprintf("scoring.thresholds[%d]", i)
		if t.Min < 0 || t.Min > 100 {
			vc.errf(tp+".min", "la soglia è una percentuale tra 0 e 100")
		}
		if mins[t.Min] {
			vc.errf(tp+".min", "soglia del %v%% ripetuta", t.Min)
		}
		mins[t.Min] = true
		low = low || t.Min == 0
		if !keyRe.MatchString(t.Outcome) {
			vc.errf(tp+".outcome", "chiave dell'esito %q non valida", t.Outcome)
		}
	}
	if len(sc.Thresholds) > 0 && !low {
		vc.warn("scoring.thresholds", "sotto la soglia più bassa non viene proposto nessun esito: aggiungi una soglia da 0%%")
	}
	scored := false
	for _, s := range vc.d.Sections {
		for i := range s.Questions {
			if _, m := s.Questions[i].points(nil); m > 0 {
				scored = true
			}
		}
	}
	if !scored {
		vc.warn("scoring", "nessuna domanda ha punteggio: le soglie non scatteranno mai")
	}
}
