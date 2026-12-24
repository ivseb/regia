package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// elenco divide un flag con più valori separati da virgole.
func elenco(s string) []string {
	out := []string{}
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// dataFlag legge una data scritta come 2026-12-10 o 2026-12-10T18:00:00Z e la restituisce completa.
func dataFlag(a *app, nome, s string) (string, error) {
	if s == "" {
		return "", nil
	}
	for _, f := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil {
			return t.Format(time.RFC3339), nil
		}
	}
	return "", a.fallito("--%s vuole una data come 2026-12-10 o 2026-12-10T18:00:00Z, non %q.", nome, s)
}

// robot riconosce dal nome i rami aperti da Renovate e Dependabot.
func robot(ramo string) bool {
	return strings.HasPrefix(ramo, "renovate/") || strings.HasPrefix(ramo, "dependabot/")
}

// prFromEvent legge la pull request dal file dell'evento di GitHub e Gitea Actions: lì ci sono il titolo, la
// bozza, l'esito e il commit del ramo (GITHUB_SHA è quello dell'unione di prova). Non c'è o non si legge: nil.
func (a *app) prFromEvent() map[string]any {
	file := a.env("GITHUB_EVENT_PATH")
	if file == "" || a.amb.NumeroPR == 0 {
		return nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var e struct {
		PR *struct {
			Title  string `json:"title"`
			URL    string `json:"html_url"`
			State  string `json:"state"`
			Draft  bool   `json:"draft"`
			Merged bool   `json:"merged"`
			Open   string `json:"created_at"`
			Head   struct {
				SHA string `json:"sha"`
			} `json:"head"`
		} `json:"pull_request"`
	}
	if json.Unmarshal(b, &e) != nil || e.PR == nil {
		return nil
	}
	p := e.PR
	stato := "open"
	switch {
	case p.Merged:
		stato = "merged"
	case p.State == "closed":
		stato = "closed"
	case p.Draft:
		stato = "draft"
	}
	return map[string]any{"title": p.Title, "url": p.URL, "state": stato, "commit": p.Head.SHA, "opened_at": p.Open}
}

// --- branch ------------------------------------------------------------------------------

// cmdBranch racconta a Regia un ramo, o la pull request per cui gira la pipeline. Senza opzioni usa ciò che la CI
// dice; con --file manda un elenco di rami già pronto, e con --complete quelli che mancano si chiudono.
func (a *app) cmdBranch(args []string) int {
	fs := a.newFlagSet("branch", true)
	testi := map[string]*string{"ref": fs.String("ref", "", ""), "target": fs.String("target", "", ""), "title": fs.String("title", "", ""),
		"state": fs.String("state", "", ""), "environment": fs.String("feeds", "", "")}
	numero := fs.Int("number", 0, "")
	principale := fs.Bool("default", false, "")
	bot := fs.Bool("bot", false, "")
	file := fs.String("file", "", "")
	completo := fs.Bool("complete", false, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	corpo := map[string]any{"format": formato, "service": svc}
	if *completo {
		if *file == "" {
			a.errore("--complete vuole --file con tutti i rami: quelli che mancano si considerano chiusi.")
			return 2
		}
		corpo["complete"] = true
	}
	if *file != "" {
		return a.sendBranchFile(*file, corpo)
	}
	switch *testi["state"] {
	case "", "open", "draft", "merged", "closed", "deleted":
	default:
		a.errore("--state deve essere open, draft, merged, closed o deleted.")
		return 2
	}
	r, ok := a.branchItem(testi, *numero, *principale, *bot)
	if !ok {
		return 2
	}
	corpo["items"] = []any{r}
	return a.sends("/api/v1/devsecops/branches", corpo, false)
}

// sendBranchFile invia l'elenco di rami già pronto in un file JSON.
func (a *app) sendBranchFile(file string, corpo map[string]any) int {
	b, err := leggi(a, file)
	if err != nil {
		return 2
	}
	var voci []json.RawMessage
	if err := json.Unmarshal(b, &voci); err != nil || len(voci) == 0 {
		a.errore("%s deve essere un array JSON con almeno un ramo.", file)
		return 2
	}
	corpo["items"] = voci
	return a.sends("/api/v1/devsecops/branches", corpo, false)
}

// branchItem compone la descrizione del ramo o della pull request dai dati della CI e dalle opzioni; ok è false se manca il ramo.
func (a *app) branchItem(testi map[string]*string, numero int, principale, bot bool) (map[string]any, bool) {
	r := map[string]any{"kind": "branch", "state": "open", "origin": "person", "at": a.now()}
	set := func(k, v string) {
		if v != "" {
			r[k] = v
		}
	}
	set("ref", a.amb.Ramo)
	// Con --ref si parla di un altro ramo: ciò che la CI sa vale per quello in cui gira.
	if x := *testi["ref"]; x == "" || x == a.amb.Ramo {
		set("commit", a.amb.Commit)
		if a.amb.NumeroPR > 0 {
			r["number"] = a.amb.NumeroPR
			set("title", a.amb.PRTitle)
			set("target", a.amb.Destinazione)
			for k, v := range a.prFromEvent() {
				set(k, fmt.Sprint(v))
			}
		}
	}
	for k, v := range testi {
		set(k, *v)
	}
	if numero > 0 {
		r["number"] = numero
	}
	if r["number"] != nil {
		r["kind"] = "pull_request"
	}
	ramo, _ := r["ref"].(string)
	if ramo == "" {
		a.errore("non so quale ramo sia (su un tag non c'è): passa --ref.")
		return nil, false
	}
	if principale {
		r["default"] = true
	}
	if bot || robot(ramo) {
		r["origin"] = "bot"
	}
	return r, true
}

// --- findings ----------------------------------------------------------------------------

// cmdFindings invia i rilievi che non riguardano una libreria (segreti, errori nel codice, configurazioni,
// licenze) da un file SARIF o dal JSON di KICS. I valori dei segreti non partono: il testo trovato si toglie prima dell'invio.
func (a *app) cmdFindings(args []string) int {
	fs := a.newFlagSet("findings", true)
	file := fs.String("file", "", "")
	categoria := fs.String("category", "", "")
	scanner := fs.String("scanner", "", "")
	ramo := fs.String("branch", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	switch *categoria {
	case "secret", "code", "config", "license":
	default:
		a.errore("--category deve essere secret, code, config o license.")
		return 2
	}
	b, err := leggi(a, *file)
	if err != nil {
		return 2
	}
	rep, err := a.codeReport(*file, b)
	if err != nil {
		return 2
	}
	return a.sendFindings(*categoria, *scanner, *ramo, "report", rep)
}

// sendFindings invia il risultato di un'analisi del codice per il ramo o per la versione in cui gira la pipeline: il file
// dello strumento (field «report») o un elenco già tradotto («findings»).
func (a *app) sendFindings(category, scanner, branch, field string, data any) int {
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	corpo := map[string]any{"format": formato, "service": svc, "category": category, "scanned_at": a.now(), field: data}
	set := func(k, v string) {
		if v != "" {
			corpo[k] = v
		}
	}
	set("scanner", scanner)
	set("commit", a.amb.Commit)
	// Su un tag, o con la versione indicata, l'analisi è di quella versione; altrimenti è del ramo.
	if branch == "" && (a.g.versione != "" || a.amb.Tag != "") {
		v, err := a.chosenVersion()
		if err != nil {
			return 2
		}
		set("version", v)
	} else {
		set("branch", primo(branch, a.amb.Ramo))
	}
	return a.sends("/api/v1/devsecops/findings", corpo, true)
}

// withoutText toglie da un risultato i pezzi di codice (snippet, valori cercati): per un segreto sono il segreto stesso.
func withoutText(v any) {
	switch x := v.(type) {
	case map[string]any:
		delete(x, "snippet")
		delete(x, "contextRegion")
		delete(x, "search_value")
		delete(x, "search_key")
		for _, y := range x {
			withoutText(y)
		}
	case []any:
		for _, y := range x {
			withoutText(y)
		}
	}
}
