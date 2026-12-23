package guided

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/guided"
)

// I dati del catalogo restano nel tenant. Al modello e al portale non vengono
// passati nomi, codici, proprietari o conteggi del catalogo.
type GuideMatch = guided.Match

type guideAdvice struct {
	Scenario string       `json:"scenario,omitempty"`
	Focus    string       `json:"focus"`
	Multi    bool         `json:"multi,omitempty"`
	Clash    bool         `json:"clash"`
	Next     string       `json:"next"`
	Size     string       `json:"size,omitempty"`
	Matches  []GuideMatch `json:"matches,omitempty"`
}

// GuideTerms riconosce sequenze di lettere e cifre Unicode per la ricerca nel catalogo.
var GuideTerms = regexp.MustCompile(`[\pL\pN]+`)

var ignoreWords = map[string]bool{"tutti": true, "tutte": true, "anche": true, "della": true, "delle": true, "dello": true, "degli": true, "nella": true, "nelle": true, "dalla": true, "dalle": true, "sulla": true, "sulle": true, "dopo": true, "prima": true, "senza": true, "essere": true, "questo": true, "questa": true, "quando": true, "vorrei": true, "gestione": true, "sistema": true, "prova": true, "viene": true, "inviare": true, "nuova": true, "nuovo": true, "avere": true, "devono": true, "possono": true, "dovrebbe": true, "abbiamo": true, "dobbiamo": true, "other": true, "which": true, "would": true, "should": true}

// GuideTokens estrae fino a novanta termini distinti per la ricerca, escludendo le parole comuni e riducendo le varianti con vocali finali.
func GuideTokens(text string) []string {
	seen := map[string]bool{}
	terms := []string{}
	for _, word := range GuideTerms.FindAllString(strings.ToLower(text), -1) {
		if len(terms) >= 90 {
			break
		}
		if utf8.RuneCountInString(word) < 5 || ignoreWords[word] {
			continue
		}
		if utf8.RuneCountInString(word) >= 6 {
			word = strings.TrimRight(word, "aeio")
		}
		if len(word) < 4 || seen[word] {
			continue
		}
		seen[word] = true
		terms = append(terms, word)
	}
	return terms
}

// Una frase che esclude esplicitamente un intervento non è una candidatura.
// Conserviamo il testo originale nello storico e per la revisione umana.
// Gli impatti registrati sul Demand hanno comunque precedenza.
var GuideExclusions = regexp.MustCompile(`(?i)\b(non (cambiare|modificare|toccare|coinvolgere)|escludiamo|escludere|nessuna modifica (a|su)|do not (change|modify|touch)|exclude)\b[^,;.!?\n]*`)

var guideTaxWord = regexp.MustCompile(`\b(impost[ae]|taxes|tax)\b`)

func guideScope(d *guidedDraft) string {
	return GuideExclusions.ReplaceAllString(strings.ToLower(guideContent(d)), " ")
}

var guideDelimiters = regexp.MustCompile(`[^\pL\pN_-]+`)

// GuideCatalog cerca corrispondenze nel catalogo usando sia i termini selezionati sia il testo normalizzato della richiesta.
func GuideCatalog(ctx context.Context, tx pgx.Tx, text, request string) ([]GuideMatch, error) {
	return guided.CatalogMatches(ctx, tx, GuideTokens(text), " "+guideDelimiters.ReplaceAllString(strings.ToLower(text), " ")+" ", request)
}

var focusRules = []struct {
	name  string
	terms []string
}{
	{"tax", []string{"aliquot", "fiscal", "tassaz", "tax rate"}},
	{"commission", []string{"provvigion", "commissions"}},
	{"payment", []string{"pagament", "incass", "quietanz", "premi", "payment"}},
	{"claims", []string{"sinistr", "indennizz", "liquidaz", "claims"}},
	{"digital", []string{"canal", "portale", "agenzi", "sportell", "portal"}},
	{"data", []string{"consens", "anagrafic", "privacy", "recapiti", "contatt"}},
}

func guideFocus(text string) string {
	text = strings.ToLower(text)
	if guideTaxWord.MatchString(text) {
		return "tax"
	}
	for _, rule := range focusRules {
		for _, term := range rule.terms {
			if strings.Contains(text, term) {
				return rule.name
			}
		}
	}
	return ""
}

var initialFields = []string{"idea", "people", "goal", "boundary", "scope", "example", "constraint"}

var demandFields = []string{"idea", "people", "goal", "boundary", "scope", "example", "constraint", "exception", "acceptance", "handover"}

func guideFields(stage string) []string {
	if stage == "demand" {
		return demandFields
	}
	return initialFields
}

func guideContent(d *guidedDraft) string {
	var text []string
	text = append(text, d.Answers["title"], d.Answers["summary"], d.Answers["weight"])
	for _, k := range guideFields(d.Stage) {
		if v := d.Answers[k]; v != "" {
			text = append(text, v)
		}
	}
	return strings.Join(text, "\n")
}

func guideAnalyze(d *guidedDraft, matches []GuideMatch, technical bool) guideAdvice {
	text := guideScope(d)
	result := matchAdvice(text, matches, technical)
	// Una divergenza è solo una domanda. Una decisione esplicita prevale
	// sugli esempi iniziali, che restano consultabili nello storico.
	has := func(terms ...string) bool {
		for _, s := range terms {
			if strings.Contains(text, s) {
				return true
			}
		}
		return false
	}
	channelConflict := has("solo online", "solo web", "solo app") && has("anche in agenzia", "anche allo sportello")
	result.Clash = d.Answers["boundary"] == "" && ((has("emission", "emess", "decorrenza") && has("incass", "pagament", "pagat")) || channelConflict)
	if result.Clash && channelConflict {
		result.Focus = "digital"
	}
	result.Next = nextQuestion(d, result)
	// Fasce sperimentali, indicate espressamente come tali nella vista tecnica.
	// Si evita una cifra quando manca una base minima o l'ipotesi è incompleta.
	if technical && len(matches) > 0 && result.Next == "ready" && !result.Clash && !has("non so", "da chiarire", "da decidere", "da definire", "da verificare", "tbd", "unknown", "undecided", "? da") {
		switch {
		case len(matches) > 4:
			result.Size = "large"
		case result.Multi:
			result.Size = "medium"
		default:
			result.Size = "small"
		}
	}
	return result
}

func matchAdvice(text string, matches []GuideMatch, technical bool) guideAdvice {
	result := guideAdvice{Focus: guideFocus(text), Multi: len(matches) > 1}
	// Il business riceve una domanda sul comportamento osservabile. Solo chi
	// pianifica può vedere la relazione o l'impatto che la giustifica.
	if result.Multi {
		result.Scenario = "channels"
	}
	for _, m := range matches {
		if m.Confirmed {
			result.Scenario = "continuity"
		}
		if m.Via != "" {
			result.Scenario = "transfer"
			break
		}
	}
	if technical {
		result.Matches = matches
	}
	if result.Focus == "" {
		for _, m := range matches {
			if m.Via != "" {
				continue
			}
			result.Focus = guideFocus(m.Capability + " " + m.App)
			if result.Focus != "" {
				break
			}
		}
	}
	if result.Focus == "" {
		result.Focus = "general"
	}
	return result
}

func nextQuestion(d *guidedDraft, result guideAdvice) string {
	next := "ready"
	for _, field := range guideFields(d.Stage) {
		if strings.TrimSpace(d.Answers[field]) == "" {
			next = field
			break
		}
	}
	// Il perimetro diventa la prossima domanda quando ci sono più sistemi da coordinare.
	if result.Multi && d.Answers["people"] != "" && d.Answers["goal"] != "" && d.Answers["scope"] == "" && d.Answers["boundary"] == "" {
		next = "scope"
	}
	if result.Clash {
		next = "boundary"
	}
	return next
}

func (s *Server) guidedContext(ctx context.Context, tx pgx.Tx, a engine.Actor, d *guidedDraft, arch bool) error {
	var matches []GuideMatch
	if arch {
		var err error
		matches, err = GuideCatalog(ctx, tx, guideScope(d), d.RequestID)
		if err != nil {
			return err
		}
	}
	d.Advice = guideAnalyze(d, matches, a.Has("element.read") && a.Has("projects.plan"))
	return nil
}
