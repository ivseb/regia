//go:build devtools

// Package fakeai è il fornitore del modello finto, senza chiavi né rete, per i test Go e gli
// e2e. Si registra solo in sviluppo (regia serve --dev) e nei test, come i
// finti connettori di internal/devtools: in produzione il tipo «fake» non esiste.
//
// Due modi d'uso:
//   - un modello qualunque (es. «fake-deep») ha un comportamento a regole, utile agli
//     e2e: «commenta DEM-1: testo» propone un commento, una chiave nella domanda la legge,
//     altrimenti cerca le parole della domanda; dopo i risultati degli strumenti risponde
//     elencando gli elementi trovati con chiave e titolo;
//   - un modello «scenario:<nome>» segue le risposte programmate con Program, una per chiamata.
//
// Ogni richiesta ricevuta si conserva (Requests), così i test controllano cosa è uscito verso
// il «fornitore» (per esempio che i dati personali fossero mascherati).
package fakeai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"regia/internal/ai"
)

// Kind è il tipo di fornitore.
const Kind = "fake"

// Modelli proposti per i livelli.
const (
	ModelFast = "fake-fast"
	ModelDeep = "fake-deep"
)

// Register descrive il tipo di fornitore. External: si comporta come un servizio esterno
// (il mascheramento si applica), così i test lo verificano.
func Register() ai.Kind {
	return ai.Kind{Key: Kind, New: New, External: true, Tools: true,
		Proposed: []ai.ModelInfo{
			{ID: ModelFast, Name: "Finto rapido", Tier: ai.TierFast},
			{ID: ModelDeep, Name: "Finto approfondito", Tier: ai.TierDeep},
		}}
}

// Step è una risposta programmata.
type Step struct {
	Text         string
	Calls        []Call
	InputTokens  int64
	OutputTokens int64
	// Err: la chiamata fallisce con questo errore (es. &ai.ProviderError{...}).
	Err error
	// Refuse: il modello rifiuta.
	Refuse bool
}

// Call è una chiamata di strumento programmata.
type Call struct {
	Name  string
	Input map[string]any
}

var (
	mu        sync.Mutex
	scenarios = map[string][]Step{}
	requests  = map[string][]ai.Request{}
)

// Program assegna allo scenario le risposte, in ordine (sostituisce le precedenti).
func Program(name string, steps ...Step) {
	mu.Lock()
	defer mu.Unlock()
	scenarios[name] = steps
	requests[name] = nil
}

// Requests sono le richieste ricevute per uno scenario (o per un modello a regole).
func Requests(name string) []ai.Request {
	mu.Lock()
	defer mu.Unlock()
	return append([]ai.Request(nil), requests[name]...)
}

type provider struct{}

// New crea il fornitore finto (la configurazione non serve).
func New(ai.ProviderConfig) (ai.Provider, error) { return provider{}, nil }

// ModelNoTools è un modello finto che il «servizio» dichiara senza strumenti, come fa Ollama:
// la prova di connessione lo segna fra quelli che fanno solo riassunti e bozze.
const ModelNoTools = "fake-no-tools"

// Models elenca i tre modelli finti: rapido, approfondito e uno senza strumenti.
func (provider) Models(context.Context) ([]ai.ModelInfo, error) {
	no := false
	return []ai.ModelInfo{{ID: ModelFast, Name: "Finto rapido", Tier: ai.TierFast}, {ID: ModelDeep, Name: "Finto approfondito", Tier: ai.TierDeep},
		{ID: ModelNoTools, Name: "Finto senza strumenti", Tools: &no}}, nil
}

func approxTokens(req ai.Request) int64 {
	n := len(req.System)
	for _, m := range req.Messages {
		n += len(m.Text)
		for _, r := range m.ToolResults {
			n += len(r.Content)
		}
		for _, c := range m.ToolCalls {
			n += len(c.Input)
		}
	}
	return int64(n/4 + 1)
}

// CountTokens conta i token come li conterà Chat (stessa stima), senza registrare la richiesta:
// così il controllo del budget prima della chiamata si prova anche con il finto.
func (provider) CountTokens(ctx context.Context, req ai.Request) (int64, error) {
	if strings.HasPrefix(req.Model, "scenario:") {
		mu.Lock()
		list := scenarios[strings.TrimPrefix(req.Model, "scenario:")]
		mu.Unlock()
		if len(list) > 0 && list[0].InputTokens > 0 {
			return list[0].InputTokens, ctx.Err()
		}
	}
	return approxTokens(req), ctx.Err()
}

// Chat risponde seguendo lo scenario scelto dal nome del modello («scenario:<nome>») e registra la richiesta per le prove; senza scenario risponde con testi finti. Finito lo scenario restituisce scenario_empty.
func (provider) Chat(ctx context.Context, req ai.Request) (*ai.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name := strings.TrimPrefix(req.Model, "scenario:")
	mu.Lock()
	requests[name] = append(requests[name], req)
	var step *Step
	if strings.HasPrefix(req.Model, "scenario:") {
		list := scenarios[name]
		if len(list) == 0 {
			mu.Unlock()
			return nil, &ai.ProviderError{Code: "scenario_empty", Msg: "lo scenario finto " + name + " non ha più risposte"}
		}
		step = &list[0]
		scenarios[name] = list[1:]
	}
	mu.Unlock()
	if step == nil {
		s := rules(req)
		step = &s
	}
	if step.Err != nil {
		return nil, step.Err
	}
	resp := &ai.Response{Model: req.Model, InputTokens: step.InputTokens, OutputTokens: step.OutputTokens}
	if resp.InputTokens == 0 {
		resp.InputTokens = approxTokens(req)
	}
	if resp.OutputTokens == 0 {
		resp.OutputTokens = int64(len(step.Text)/4 + 1)
	}
	resp.Message = ai.Message{Role: ai.RoleAssistant, Text: step.Text}
	for i, c := range step.Calls {
		in, _ := json.Marshal(c.Input)
		resp.Message.ToolCalls = append(resp.Message.ToolCalls, ai.ToolCall{ID: fmt.Sprintf("finto_%d", i+1), Name: c.Name, Input: in})
	}
	switch {
	case step.Refuse:
		resp.Stop = ai.StopRefusal
	case len(resp.Message.ToolCalls) > 0:
		resp.Stop = ai.StopToolUse
	default:
		resp.Stop = ai.StopEnd
	}
	return resp, nil
}

// ChatStream risponde come Chat e passa il testo a pezzi (una parola alla volta, con una
// piccola pausa), così l'interfaccia e i test vedono la risposta crescere.
func (p provider) ChatStream(ctx context.Context, req ai.Request, onText func(string)) (*ai.Response, error) {
	resp, err := p.Chat(ctx, req)
	if err != nil {
		return nil, err
	}
	text := resp.Message.Text
	for text != "" {
		i := strings.IndexByte(text, ' ')
		part := text
		if i >= 0 {
			part = text[:i+1]
		}
		text = text[len(part):]
		onText(part)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(StreamPause):
		}
	}
	return resp, nil
}

// StreamPause è la pausa fra i pezzi del testo in streaming.
var StreamPause = 15 * time.Millisecond

var (
	keyRe     = regexp.MustCompile(`\b[A-Z][A-Z0-9_]{0,19}-[1-9][0-9]*\b`)
	commentRe = regexp.MustCompile(`(?is)^\s*commenta\s+([A-Z][A-Z0-9_]{0,19}-[1-9][0-9]*)\s*[:,]?\s*(.+)$`)
	listRe    = regexp.MustCompile(`(?m)^([A-Z][A-Z0-9_]{0,19}-[A-Z0-9_.-]+) · [^·]* · [^·]* · (.+)$`)
	readRe    = regexp.MustCompile(`(?m)^chiave: (\S+)\n(?:.*\n)*?titolo: (.+)$`)
)

// GraphMarker è la riga del formato che il prompt delle domande sul grafo chiede al modello:
// con questa nelle istruzioni il finto traduce la domanda in una query.
const GraphMarker = "QUERY: la query"

var (
	graphFixRe   = regexp.MustCompile(`(?s)^La query «(.*)» non è valida: .*\(frammento: «(.*)»\)`)
	graphQuoteRe = regexp.MustCompile("`([^`]+)`")
	clauseRe     = regexp.MustCompile(`-?[^\s:"]+:\s*(?:"[^"]*"|\S+)|"[^"]*"|\S+`)
	graphWords   = []struct{ prefix, clause string }{
		{"applicazion", "tipo: application"},
		// Relazioni e sottoquery: il campo delle vulnerabilità di DevSecOps.
		{"vulnerabil", "scadenza_vulnerabilità: <oggi"},
		{"richiest", "tipo: business_request"},
		{"rischi", "tipo: risk"},
		{"incident", "tipo: incident"},
		{"attivit", "tipo: task"},
		{"apert", "fase: aperta"},
		{"chius", "fase: chiusa"},
		{"mie", "assegnatario: me"},
		{"miei", "assegnatario: me"},
		// Un campo che non esiste: il motore lo rifiuta e la correzione lo toglie.
		{"critic", "criticità: alta"},
	}
)

// graphRules: la query tra apici inversi nella domanda, se c'è; altrimenti le parole note
// della domanda diventano clausole. Nel giro di correzione toglie la clausola sbagliata.
func graphRules(req ai.Request) Step {
	last := req.Messages[len(req.Messages)-1].Text
	if m := graphFixRe.FindStringSubmatch(last); m != nil {
		var keep []string
		dropped := false
		for _, c := range clauseRe.FindAllString(m[1], -1) {
			if !dropped && m[2] != "" && strings.Contains(c, strings.TrimSpace(m[2])) {
				dropped = true
				continue
			}
			keep = append(keep, c)
		}
		return Step{Text: "QUERY: " + strings.Join(keep, " ") + "\nEXPLANATION: Ho tolto «" + m[2] + "», che il catalogo non conosce."}
	}
	if m := graphQuoteRe.FindStringSubmatch(last); m != nil {
		return Step{Text: "QUERY: " + m[1] + "\nEXPLANATION: Ho usato la query che hai scritto."}
	}
	var clauses []string
	for _, w := range strings.Fields(strings.ToLower(last)) {
		w = strings.Trim(w, "?.,;:!«»\"'")
		for _, g := range graphWords {
			if strings.HasPrefix(w, g.prefix) && !slices.Contains(clauses, g.clause) {
				clauses = append(clauses, g.clause)
				break
			}
		}
	}
	if len(clauses) == 0 {
		clauses = []string{strings.Trim(last, "?")}
	}
	return Step{Text: "QUERY: " + strings.Join(clauses, " ") + "\nEXPLANATION: Ho cercato gli elementi che la domanda nomina."}
}

// Marcatori dei compiti dell'assistente nella scheda (internal/ai/card.go).
const (
	CardSummaryMarker = "Compito: riassumi l'elemento"
	CardGapsMarker    = "Compito: cosa manca per decidere"
	CardDraftMarker   = "Compito: scrivi"
	CardTriageMarker  = "Compito: la persona sta creando"
)

var (
	dataRe     = regexp.MustCompile(`(?s)<data source="([^"]*)">\n(.*?)\n</data>`)
	lineFldRe  = regexp.MustCompile(`(?m)^(chiave|titolo|fase): (.+)$`)
	commentQRe = regexp.MustCompile(`(?m)^\[(c\d+)\] ([^,]+), [0-9-]+: (.*\?.*)$`)
	linkedRe   = regexp.MustCompile(`(?m)^- (?:genitore|figlio|relazione[^:]*): (\S+) `)
	itemRe     = regexp.MustCompile(`(?m)^- (\S+) · ([^·\n]+) · (.+)$`)
	fieldLnRe  = regexp.MustCompile(`(?m)^- (\S+) · [^:\n]+: (.+)$`)
	fwordRe    = regexp.MustCompile(`[\p{L}\p{N}]{4,}`)
)

// blocks: i dati delimitati del messaggio, per origine.
func blocks(text string) map[string]string {
	out := map[string]string{}
	for _, m := range dataRe.FindAllStringSubmatch(text, -1) {
		out[m[1]] = m[2]
	}
	return out
}

// cardRules: risposte deterministiche per riassunto, mancanze, bozze e analisi alla creazione.
func cardRules(req ai.Request) Step {
	user := req.Messages[len(req.Messages)-1].Text
	bl := blocks(user)
	var el string
	for k, v := range bl {
		if strings.Contains(v, "chiave: ") {
			el = bl[k]
		}
	}
	f := map[string]string{}
	for _, m := range lineFldRe.FindAllStringSubmatch(el, -1) {
		if _, ok := f[m[1]]; !ok {
			f[m[1]] = strings.TrimSpace(m[2])
		}
	}
	switch {
	case strings.Contains(req.System, CardSummaryMarker):
		return cardSummary(f, el)
	case strings.Contains(req.System, CardGapsMarker):
		return cardGaps(el)
	case strings.Contains(req.System, CardTriageMarker):
		return cardTriage(bl)
	}
	return cardDraft(req, bl, f)
}

// cardSummary risponde al riassunto della scheda con fase ed eventuale collegamento.
func cardSummary(f map[string]string, el string) Step {
	text := fmt.Sprintf("%s «%s» è in fase %s.", f["chiave"], f["titolo"], f["fase"])
	if m := linkedRe.FindStringSubmatch(el); m != nil {
		text += " È collegata a " + m[1] + "."
	}
	return Step{Text: text}
}

// cardGaps risponde alle mancanze: domande senza risposta e un collegamento inventato.
func cardGaps(el string) Step {
	var items []map[string]string
	for _, m := range commentQRe.FindAllStringSubmatch(el, -1) {
		items = append(items, map[string]string{"kind": "question", "text": "Nessuno ha risposto alla domanda di " + strings.TrimSpace(m[2]) + ".", "comment": m[1]})
	}
	if strings.Contains(el, "inventa") {
		items = append(items, map[string]string{"kind": "relation", "text": "Manca il collegamento a un elemento inventato.", "element": "ZZZ-999"})
	}
	b, _ := json.Marshal(map[string]any{"gaps": items})
	return Step{Text: string(b)}
}

// cardTriage risponde all'analisi alla creazione: duplicati, campi e collegamenti dedotti dalle parole del testo.
func cardTriage(bl map[string]string) Step {
	nuovo := strings.ToLower(bl["nuovo elemento"])
	words := fwordRe.FindAllString(nuovo, -1)
	out := map[string]any{"duplicates": []any{}, "fields": []any{}, "links": []any{}}
	var dups, fields, links []any
	for _, m := range itemRe.FindAllStringSubmatch(bl["similar"], -1) {
		common := 0
		for _, w := range fwordRe.FindAllString(strings.ToLower(m[3]), -1) {
			if slices.Contains(words, w) {
				common++
			}
		}
		if common >= 2 {
			dups = append(dups, map[string]string{"element": m[1], "reason": "Stesse parole nel titolo."})
		}
	}
	for _, m := range fieldLnRe.FindAllStringSubmatch(bl["fields"], -1) {
		for _, o := range strings.Split(m[2], ",") {
			o = strings.TrimSpace(o)
			// Il valore si propone se il testo lo nomina: una parola, un nome di più parole
			// (un'applicazione), o il nome dopo il numero di una scala («3 · Probabile»).
			name := strings.ToLower(o)
			if i := strings.LastIndex(name, "· "); i >= 0 {
				name = strings.TrimSpace(name[i+len("· "):])
			}
			if o != "" && (slices.Contains(words, name) || (strings.Contains(name, " ") && strings.Contains(nuovo, name))) {
				fields = append(fields, map[string]string{"field": m[1], "value": o, "reason": "Il testo dice «" + name + "»."})
				break
			}
		}
	}
	for _, m := range itemRe.FindAllStringSubmatch(bl["collegamenti possibili"], -1) {
		if t := strings.ToLower(strings.TrimSpace(m[3])); t != "" && strings.Contains(nuovo, t) {
			links = append(links, map[string]string{"element": m[1], "reason": "Il testo la nomina."})
		}
	}
	if dups != nil {
		out["duplicates"] = dups
	}
	if fields != nil {
		out["fields"] = fields
	}
	if links != nil {
		out["links"] = links
	}
	b, _ := json.Marshal(out)
	return Step{Text: string(b)}
}

// cardDraft risponde alle bozze (descrizione, risposta a chi ha aperto, aggiornamento) con le indicazioni della persona.
func cardDraft(req ai.Request, bl, f map[string]string) Step {
	hint := strings.TrimSpace(bl["indicazioni della persona"])
	var text string
	switch {
	case strings.Contains(req.System, "nuova descrizione"):
		text = "Contesto: " + f["titolo"] + ".\n\nBisogno: da definire."
	case strings.Contains(req.System, "per chi ha aperto"):
		text = "La sua richiesta " + f["chiave"] + " è in fase " + f["fase"] + "."
	default:
		text = "Aggiornamento su " + f["chiave"] + ": la fase è " + f["fase"] + "."
	}
	if hint != "" {
		text += " " + hint
	}
	return Step{Text: text}
}

var wikiCtxRe = regexp.MustCompile(`(?s)<data source="wiki personale">.*?</data>\s*`)

// withoutWiki toglie dai messaggi il contesto della wiki personale, così le regole dell'assistente
// e delle domande sul grafo leggono solo la domanda della persona.
func withoutWiki(req ai.Request) ai.Request {
	msgs := make([]ai.Message, len(req.Messages))
	for i, m := range req.Messages {
		m.Text = wikiCtxRe.ReplaceAllString(m.Text, "")
		msgs[i] = m
	}
	req.Messages = msgs
	return req
}

var (
	wikiElemRe = regexp.MustCompile(`(?m)^([A-Z][A-Z0-9_]{0,19}-[1-9][0-9]*) · ([^·\n]+) · ([^·\n]*) · ([^·\n]+?)(?: · .*)?$`)
	wikiConvRe = regexp.MustCompile(`(?m)^\[(\d{4}-\d{2}-\d{2}), «[^»]*»\] (Domanda|Risposta): (.+)$`)
)

// wikiRules aggiorna la wiki in modo deterministico: «Le mie priorità» con gli elementi delle
// fonti, una pagina per ogni progetto, «Registro delle decisioni» con le frasi delle
// conversazioni che parlano di una decisione. Dopo i risultati degli strumenti conclude.
func wikiRules(req ai.Request) Step {
	last := req.Messages[len(req.Messages)-1]
	if len(last.ToolResults) > 0 {
		n := 0
		var errs []string
		for _, r := range last.ToolResults {
			if r.IsError {
				errs = append(errs, r.Content)
			} else if strings.Contains(r.Content, "salvata") {
				n++
			}
		}
		if len(errs) > 0 {
			return Step{Text: fmt.Sprintf("Aggiornate %d pagine; non riuscite: %s", n, strings.Join(errs, "; "))}
		}
		return Step{Text: fmt.Sprintf("Aggiornate %d pagine della wiki.", n)}
	}
	bl := blocks(last.Text)
	var prio []string
	var calls []Call
	for _, origin := range []string{"elementi seguiti o creati, cambiati dall'ultimo aggiornamento", "aggiunte a mano"} {
		for _, m := range wikiElemRe.FindAllStringSubmatch(bl[origin], -1) {
			key, typ, state, title := m[1], strings.TrimSpace(m[2]), strings.TrimSpace(m[3]), strings.TrimSpace(m[4])
			prio = append(prio, fmt.Sprintf("- %s — %s (%s)", key, title, state))
			if strings.Contains(strings.ToLower(typ), "progetto") || strings.Contains(strings.ToLower(typ), "project") {
				calls = append(calls, Call{Name: "wiki_write", Input: map[string]any{"page": title,
					"text": fmt.Sprintf("Progetto %s, fase %s.\n\nDa seguire: avanzamento e decisioni.", key, state), "note": "progetto " + key}})
			}
		}
	}
	var decisions []string
	for _, m := range wikiConvRe.FindAllStringSubmatch(bl["conversazioni con l'assistente"], -1) {
		if strings.Contains(strings.ToLower(m[3]), "decis") {
			decisions = append(decisions, fmt.Sprintf("- %s: %s", m[1], m[3]))
		}
	}
	if len(prio) > 0 {
		calls = append([]Call{{Name: "wiki_write", Input: map[string]any{"page": "Le mie priorità",
			"text": "Elementi da seguire:\n\n" + strings.Join(prio, "\n"), "note": "priorità dalle fonti"}}}, calls...)
	}
	if len(decisions) > 0 {
		calls = append(calls, Call{Name: "wiki_write", Input: map[string]any{"page": "Registro delle decisioni",
			"text": strings.Join(decisions, "\n"), "note": "decisioni dalle conversazioni"}})
	}
	if len(calls) == 0 {
		return Step{Text: "Niente da aggiornare."}
	}
	return Step{Calls: calls}
}

// rules è il comportamento a regole dei modelli non programmati.
func rules(req ai.Request) Step {
	if strings.HasPrefix(req.System, "REGIA_DISCOVERY_1") {
		return Step{Text: `{"title":"Governare le vulnerabilità in produzione","summary":"Identificare le applicazioni esposte e avvisare i responsabili [1].","citations":[1],"facts":["Il team raccoglie segnalazioni [1]."],"gaps":["Da chiarire le eccezioni."],"questions":["Chi valida le eccezioni?"],"requirements":["Associare la vulnerabilità al rilascio."],"tasks":["Importazione degli esiti"],"criteria":"Un responso per versione","impacts":"Catalogo","estimate":""}`}
	}

	if strings.HasPrefix(req.System, "REGIA_GUIDED_DRAFT_1") {
		return Step{Text: `{"title":"Verificare il premio al pagamento","summary":"L’agenzia vuole evitare di ricalcolare a mano il premio della polizza.","question":"Una polizza emessa a dicembre e incassata a gennaio segue la data di incasso?","why":"Evitiamo esiti diversi fra sportello e portale.","check":"Una collega verifica lo stesso esempio nei due canali."}`}
	}
	if strings.Contains(req.System, "impacts: array di oggetti") {
		return Step{Text: `{"title":"Riepilogo di prova","summary":"Sintesi da verificare","requirements":[],"questions":[],"impacts":[]}`}
	}
	if strings.Contains(req.System, ai.WikiMarker) {
		return wikiRules(req)
	}
	if !strings.Contains(req.System, "Lavori sulla scheda di un elemento") {
		req = withoutWiki(req)
	}
	if strings.Contains(req.System, GraphMarker) {
		return graphRules(req)
	}
	if strings.Contains(req.System, ai.GRCSystemMarker) {
		return grcRules(req)
	}
	if strings.Contains(req.System, ai.QuestionnaireSystemMarker) {
		return questionnaireRules(req)
	}
	if strings.Contains(req.System, ai.RegressionSystemMarker) {
		return regressionRules(req.Messages[len(req.Messages)-1].Text)
	}
	if strings.Contains(req.System, ai.ImpactsSystemMarker) {
		return impactsRules(req.Messages[len(req.Messages)-1].Text)
	}
	if strings.Contains(req.System, ai.RiskSystemMarker) {
		return riskRules(req.Messages[len(req.Messages)-1].Text)
	}
	if strings.Contains(req.System, ai.PlanMarker) {
		return Step{Text: `{"advice":"Verificare la disponibilità del team e anticipare la preparazione dei test.","steps":[{"title":"Verificare i requisiti del progetto","effort":2,"after":0,"milestone":false,"reason":"Verifica del perimetro"},{"title":"Predisporre la soluzione","effort":4,"after":1,"milestone":false,"reason":"Realizzazione e collaudo"},{"title":"Consegna per verifica","milestone":true,"after":2}]}`}
	}
	if strings.Contains(req.System, ai.StoriesSystemMarker) {
		return storiesRules(req.Messages[len(req.Messages)-1].Text)
	}
	if strings.Contains(req.System, ai.TestCasesSystemMarker) {
		return testCasesRules(req.Messages[len(req.Messages)-1].Text)
	}
	if strings.Contains(req.System, "Lavori sulla scheda di un elemento") {
		return cardRules(req)
	}
	return toolRules(req)
}

// toolRules risponde ai messaggi che usano gli strumenti: riassume i risultati arrivati, oppure sceglie lo strumento dal testo.
func toolRules(req ai.Request) Step {
	last := req.Messages[len(req.Messages)-1]
	if len(last.ToolResults) > 0 {
		return toolResultsReply(last.ToolResults)
	}
	q := strings.TrimSpace(last.Text)
	if len(req.Tools) == 0 {
		return Step{Text: "Bozza (senza strumenti): " + q}
	}
	if m := commentRe.FindStringSubmatch(q); m != nil {
		return Step{Calls: []Call{{Name: "comment", Input: map[string]any{"element": m[1], "text": strings.TrimSpace(m[2])}}}}
	}
	if k := keyRe.FindString(q); k != "" {
		return Step{Calls: []Call{{Name: "read", Input: map[string]any{"element": k}}}}
	}
	words := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(q, "cerca "), "Cerca "))
	return Step{Calls: []Call{{Name: "search", Input: map[string]any{"text": words}}}}
}

// toolResultsReply riassume i risultati degli strumenti: proposta preparata, elementi trovati o errori.
func toolResultsReply(results []ai.ToolResult) Step {
	var found, errs, props []string
	for _, r := range results {
		switch {
		case r.IsError:
			errs = append(errs, r.Content)
		case strings.HasPrefix(r.Content, "Proposta preparata"):
			props = append(props, r.Content)
		default:
			for _, m := range listRe.FindAllStringSubmatch(r.Content, -1) {
				found = append(found, m[1]+" «"+strings.TrimSpace(m[2])+"»")
			}
			for _, m := range readRe.FindAllStringSubmatch(r.Content, -1) {
				found = append(found, m[1]+" «"+strings.TrimSpace(m[2])+"»")
			}
		}
	}
	switch {
	case len(props) > 0:
		return Step{Text: "Ho preparato la proposta: confermala o rifiutala qui sotto."}
	case len(found) > 0:
		// In Markdown, come i modelli veri: il pannello lo rende (grassetto, elenco).
		return Step{Text: "Ho **trovato**:\n\n- " + strings.Join(found, "\n- ")}
	case len(errs) > 0:
		return Step{Text: "Non ci sono riuscito: " + strings.Join(errs, "; ")}
	}
	return Step{Text: "Non ho trovato elementi che corrispondono."}
}
