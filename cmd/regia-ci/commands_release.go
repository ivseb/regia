package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// --- release e deploy --------------------------------------------------------------------

func (a *app) cmdRelease(args []string) int {
	fs := a.newFlagSet("release", true)
	note := fs.String("notes-file", "", "")
	change := fs.String("change", "", "")
	img := fs.String("image", "", "")
	digest := fs.String("digest", a.digest, "")
	stato := fs.String("state", "", "")
	titolo := fs.String("change-title", "", "")
	provisional := fs.Bool("provisional", false, "")
	alias := fs.String("change-alias", "", "")
	expected := fs.String("planned-for", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	switch *stato {
	case "", "candidate", "approved", "published", "withdrawn":
	default:
		a.errore("--state deve essere candidate, approved, published o withdrawn.")
		return 2
	}
	if *provisional && *change == "" {
		a.errore("--provisional vale per il numero del change: aggiungi --change.")
		return 2
	}
	quando, err := dataFlag(a, "planned-for", *expected)
	if err != nil {
		return 2
	}
	// Con --state si parla della versione, non di dove gira: l'ambiente non serve.
	amb := a.g.ambiente
	if *stato == "" {
		if amb, err = a.environmentRequired(); err != nil {
			return 2
		}
	}
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	v, err := a.chosenVersion()
	if err != nil {
		return 2
	}
	corpo := map[string]any{"format": formato, "service": svc, "version": v, "at": a.now()}
	set := func(k, val string) {
		if val != "" {
			corpo[k] = val
		}
	}
	set("environment", amb)
	set("state", *stato)
	set("planned_for", quando)
	if *provisional {
		corpo["change_provisional"] = true
	}
	if l := elenco(*alias); len(l) > 0 {
		corpo["change_aliases"] = l
	}
	set("commit", a.amb.Commit)
	set("image", *img)
	set("digest", *digest)
	set("change_number", *change)
	set("release_url", a.amb.Esecuzione)
	if *note != "" {
		b, err := leggi(a, *note)
		if err != nil {
			return 2
		}
		// Il contratto non ha un campo per le note: il titolo del change è la loro prima riga.
		for _, riga := range strings.Split(string(b), "\n") {
			if t := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(riga), "#")); t != "" {
				set("change_title", troncato(t, 200))
				break
			}
		}
	}
	set("change_title", *titolo)
	return a.sends("/api/v1/devsecops/releases", corpo, false)
}

func (a *app) cmdDeploy(args []string) int {
	fs := a.newFlagSet("deploy", true)
	stato := fs.String("status", "succeeded", "")
	digest := fs.String("digest", a.digest, "")
	rif := fs.String("ref", "", "")
	// Dove risponde l'installazione (--url è già l'indirizzo di Regia) e chi ha autorizzato l'arrivo.
	altri := map[string]*string{"rework_for": fs.String("rework-for", "", ""), "change_number": fs.String("change", "", ""),
		"requested_by": fs.String("requested-by", "", ""), "approved_by": fs.String("approved-by", "", ""), "approved_at": fs.String("approved-at", "", ""),
		"health": fs.String("health", "", ""), "note": fs.String("note", "", ""), "branch": fs.String("branch", "", "")}
	where := a.whereFlags(fs)
	temporary := fs.Bool("temporary", false, "")
	expires := fs.String("expires-at", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	switch *stato {
	case "running", "succeeded", "failed", "rolled_back", "waiting", "removed":
	default:
		a.errore("--status deve essere running, succeeded, failed, rolled_back, waiting (approvata, non ancora installata) o removed (lì non gira più).")
		return 2
	}
	switch *altri["health"] {
	case "", "healthy", "degraded", "unknown":
	default:
		a.errore("--health deve essere healthy, degraded o unknown.")
		return 2
	}
	fine, err := dataFlag(a, "expires-at", *expires)
	if err != nil {
		return 2
	}
	if fine != "" && !*temporary {
		a.errore("--expires-at vale per un ambiente temporaneo: aggiungi --temporary.")
		return 2
	}
	amb, err := a.environmentRequired()
	if err != nil {
		return 2
	}
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	v, err := a.chosenVersion()
	if err != nil {
		return 2
	}
	corpo := map[string]any{"format": formato, "service": svc, "environment": amb, "version": v,
		"status": *stato, "source": "deploy", "at": a.now()}
	if *temporary {
		corpo["temporary"] = true
		if *altri["branch"] == "" {
			*altri["branch"] = a.amb.Ramo
		}
		if fine != "" {
			corpo["expires_at"] = fine
		}
	}
	// Regia riconosce un deploy dal suo external_ref: senza l'ambiente due deploy dello stesso
	// run (prod e demo) si sovrascriverebbero.
	// Con --ref il riferimento lo sceglie chi chiama: lo stesso deploy dichiarato più volte
	// (fuori da una CI, o da un'esecuzione ripetuta) non crea doppioni.
	switch {
	case *rif != "":
		corpo["external_ref"] = *rif + "#" + amb
	case a.amb.Esecuzione != "":
		corpo["external_ref"] = a.amb.Esecuzione + "#" + amb
	}
	if *digest != "" {
		corpo["digest"] = *digest
	}
	if err := where.addTo(corpo); err != nil {
		a.errore("%v", err)
		return 2
	}
	for k, v := range altri {
		if *v != "" {
			corpo[k] = *v
		}
	}
	return a.sends("/api/v1/devsecops/deployments", corpo, false)
}

// --- gate --------------------------------------------------------------------------------

func (a *app) cmdGate(args []string) int {
	fs := a.newFlagSet("gate", true)
	change := fs.String("change", "", "")
	richiesta := fs.String("request", "", "")
	strict := fs.Bool("require-block", false, "")
	fingerprint := fs.String("digest", a.digest, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	amb, err := a.environmentRequired()
	if err != nil {
		return 2
	}
	corpo := map[string]any{"format": formato, "environment": amb}
	set := func(k, v string) {
		if v != "" {
			corpo[k] = v
		}
	}
	set("application", a.g.applicazion)
	set("service", primo(a.g.servizio, a.amb.defaultService()))
	set("version", primo(a.g.versione, a.amb.defaultVersion()))
	set("commit", a.amb.Commit)
	set("change", *change)
	set("request", *richiesta)
	set("digest", *fingerprint)
	r, err := a.sendJSON("/api/v1/devsecops/gate", corpo, false, 409)
	if err != nil {
		return 2
	}
	if r == nil {
		return 0
	}
	var g struct {
		Mode       string `json:"mode"`
		Result     string `json:"result"`
		Summary    string `json:"summary"`
		Overridden bool   `json:"overridden"`
		URL        string `json:"url"`
		Reasons    []struct {
			Label, Status, Message, Detail, URL string
		} `json:"reasons"`
	}
	if err := json.Unmarshal(r.Corpo, &g); err != nil || (g.Result != "pass" && g.Result != "fail" && g.Result != "warn") {
		if r.Stato == 409 {
			return 1
		}
		a.errore("nessun esito valido per il gate")
		return 2
	}
	fmt.Fprintf(a.out, "Gate: %s", g.Result)
	if g.Overridden {
		fmt.Fprint(a.out, " (con deroga approvata)")
	}
	if g.Summary != "" {
		fmt.Fprintf(a.out, " — %s", g.Summary)
	}
	fmt.Fprintln(a.out)
	for _, m := range g.Reasons {
		if m.Status == "pass" {
			continue
		}
		fmt.Fprintf(a.out, "  - %s: %s %s\n", m.Label, m.Message, m.URL)
		if m.Detail != "" {
			fmt.Fprintf(a.out, "    %s\n", m.Detail)
		}
	}
	if g.URL != "" {
		fmt.Fprintf(a.out, "Dettaglio: %s\n", g.URL)
	}
	if *strict && g.Mode != "block" {
		a.errore("l’ambiente richiede una politica bloccante")
		return 2
	}
	if r.Stato == 409 || g.Result == "fail" {
		fmt.Fprintln(a.err, "regia-ci: rilascio bloccato dal gate di Regia.")
		return 1
	}
	return 0
}

// --- junit -------------------------------------------------------------------------------

func (a *app) cmdJUnit(args []string) int {
	fs := a.newFlagSet("junit", true)
	file := fs.String("file", "", "")
	change := fs.String("change", "", "")
	ciclo := fs.String("cycle", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	if a.g.applicazion == "" {
		a.errore("i test si legano a un'applicazione: imposta REGIA_APPLICATION (o --application) con il codice del catalogo.")
		return 2
	}
	b, err := leggi(a, *file)
	if err != nil {
		return 2
	}
	q := queryParams{}
	q.add("application", a.g.applicazion)
	q.add("version", primo(a.g.versione, a.amb.defaultVersion()))
	q.add("environment", a.g.ambiente)
	q.add("change", *change)
	q.add("cycle", *ciclo)
	r, err := a.invia("/api/v1/testing/junit"+q.codifica(), "application/xml", b, true)
	if err != nil {
		return 2
	}
	a.riassunto(r)
	return 0
}

// queryParams è un minuscolo costruttore di query che salta i valori vuoti.
type queryParams []string

func (q *queryParams) add(k, v string) {
	if v != "" {
		*q = append(*q, k+"="+pathEscapeQuery(v))
	}
}

func (q queryParams) codifica() string {
	if len(q) == 0 {
		return ""
	}
	return "?" + strings.Join(q, "&")
}

func pathEscapeQuery(s string) string {
	return strings.ReplaceAll(pathEscape(s), "+", "%2B")
}
