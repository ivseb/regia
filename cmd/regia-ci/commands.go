package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const formato = "regia.devsecops/v1"

func (a *app) comandi() map[string]func([]string) int {
	return map[string]func([]string) int{
		"info": a.cmdInfo, "sbom": a.cmdSBOM, "vuln": a.cmdVuln, "scan": a.cmdScan, "check": a.cmdCheck,
		"release": a.cmdRelease, "deploy": a.cmdDeploy, "gate": a.cmdGate, "junit": a.cmdJUnit,
		"commits": a.cmdCommits, "op-status": a.cmdOpStatus, "inventory": a.cmdInventory, "updates": a.cmdUpdates,
		"branch": a.cmdBranch, "findings": a.cmdFindings,
	}
}

// --- dati comuni -------------------------------------------------------------------------

func (a *app) servizio() (map[string]any, error) {
	nome := primo(a.g.servizio, a.amb.defaultService())
	if nome == "" {
		return nil, a.fallito("non so quale servizio sia: imposta REGIA_SERVICE (o --service); fuori da una CI riconosciuta imposta anche REGIA_VERSION.")
	}
	s := map[string]any{"name": nome}
	if a.amb.Repository != "" {
		s["repository"] = a.amb.Repository
	}
	if a.amb.Provider != "" {
		s["provider"] = a.amb.Provider
	}
	if a.amb.RepoURL != "" {
		s["url"] = a.amb.RepoURL
	}
	if a.g.applicazion != "" {
		s["application"] = a.g.applicazion
	}
	return s, nil
}

func (a *app) chosenVersion() (string, error) {
	v := primo(a.g.versione, a.amb.defaultVersion())
	if v == "" {
		return "", a.fallito("non so quale versione sia: imposta REGIA_VERSION (o --version-id).")
	}
	return v, nil
}

func (a *app) environmentRequired() (string, error) {
	if a.g.ambiente == "" {
		return "", a.fallito("serve l'ambiente: imposta REGIA_ENVIRONMENT o passa --environment (per esempio prod).")
	}
	return a.g.ambiente, nil
}

func (a *app) now() string { return a.ora().UTC().Format(time.RFC3339) }

func leggi(a *app, file string) ([]byte, error) {
	if file == "" {
		return nil, a.fallito("manca --file.")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, a.fallito("non riesco a leggere %s: %v", file, err)
	}
	return b, nil
}

func readJSON(a *app, file string) (json.RawMessage, error) {
	b, err := leggi(a, file)
	if err != nil {
		return nil, err
	}
	if !json.Valid(b) {
		return nil, a.fallito("%s non è un JSON valido.", file)
	}
	return json.RawMessage(b), nil
}

// sends invia un corpo JSON e stampa il riassunto.
func (a *app) sends(percorso string, corpo any, gz bool) int {
	r, err := a.sendJSON(percorso, corpo, gz)
	if err != nil {
		return 2
	}
	a.riassunto(r)
	return 0
}

// --- info --------------------------------------------------------------------------------

func (a *app) cmdInfo(args []string) int {
	fs := a.newFlagSet("info", true)
	js := fs.Bool("json", false, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	servizio := primo(a.g.servizio, a.amb.defaultService())
	versione := primo(a.g.versione, a.amb.defaultVersion())
	if *js {
		b, _ := json.MarshalIndent(map[string]any{
			"sistema": a.amb.Sistema, "provider": a.amb.Provider, "repository": a.amb.Repository,
			"servizio": servizio, "applicazione": a.g.applicazion, "versione": versione, "commit": a.amb.Commit,
			"ramo": a.amb.Ramo, "tag": a.amb.Tag, "esecuzione": a.amb.Esecuzione, "ambiente": a.g.ambiente,
			"regia": a.g.url, "token": a.token != "",
		}, "", "  ")
		fmt.Fprintln(a.out, string(b))
		return 0
	}
	sistema := a.amb.Sistema
	if sistema == "" {
		sistema = "nessuno riconosciuto"
	}
	riga := func(etichetta, v string) {
		if v == "" {
			v = "-"
		}
		fmt.Fprintf(a.out, "%-13s %s\n", etichetta+":", v)
	}
	riga("Sistema di CI", sistema)
	riga("Repository", a.amb.Repository)
	riga("Provider", a.amb.Provider)
	riga("Servizio", servizio)
	riga("Applicazione", a.g.applicazion)
	riga("Versione", versione)
	riga("Commit", a.amb.Commit)
	riga("Ramo", a.amb.Ramo)
	riga("Tag", a.amb.Tag)
	riga("Esecuzione", a.amb.Esecuzione)
	riga("Ambiente", a.g.ambiente)
	riga("Regia", a.g.url)
	tok := "non impostato (REGIA_TOKEN)"
	if a.token != "" {
		tok = "impostato"
	}
	riga("Token", tok)
	return 0
}

// --- sbom e vuln -------------------------------------------------------------------------

func (a *app) cmdSBOM(args []string) int {
	fs := a.newFlagSet("sbom", true)
	file := fs.String("file", "", "")
	digest := fs.String("digest", a.digest, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	doc, err := readJSON(a, *file)
	if err != nil {
		return 2
	}
	return a.sendSBOM(doc, *digest)
}

func (a *app) sendSBOM(doc json.RawMessage, digest string) int {
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	v, err := a.chosenVersion()
	if err != nil {
		return 2
	}
	corpo := map[string]any{"format": formato, "service": svc, "version": v, "document": doc}
	if digest != "" {
		corpo["digest"] = digest
	}
	return a.sends("/api/v1/devsecops/sboms", corpo, true)
}

func (a *app) cmdVuln(args []string) int {
	fs := a.newFlagSet("vuln", true)
	file := fs.String("file", "", "")
	scanner := fs.String("scanner", "grype", "")
	ramo := fs.String("branch", "", "")
	digest := fs.String("digest", a.digest, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	rep, err := readJSON(a, *file)
	if err != nil {
		return 2
	}
	return a.sendVuln(rep, *scanner, *ramo, *digest)
}

func (a *app) sendVuln(rep json.RawMessage, scanner, ramo, digest string) int {
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	v, err := a.chosenVersion()
	if err != nil {
		return 2
	}
	corpo := map[string]any{"format": formato, "service": svc, "version": v, "scanner": scanner,
		"scanned_at": a.now(), "report": rep}
	if ramo != "" {
		corpo["branch"] = ramo
	}
	if a.g.ambiente != "" {
		corpo["environment"] = a.g.ambiente
	}
	if digest != "" {
		corpo["digest"] = digest
	}
	return a.sends("/api/v1/devsecops/vuln-reports", corpo, true)
}

// --- scan --------------------------------------------------------------------------------

func (a *app) cmdScan(args []string) int {
	fs := a.newFlagSet("scan", true)
	digest := fs.String("digest", a.digest, "")
	img := fs.String("image", "", "")
	dir := fs.String("dir", "", "")
	file := fs.String("file", "", "")
	pronta := fs.String("sbom", "", "")
	ramo := fs.String("branch", "", "")
	vuoto := fs.Bool("allow-empty", false, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	if countSources(*img, *dir, *file, *pronta) != 1 {
		a.errore("scan vuole uno solo tra --image, --dir, --file e --sbom.")
		return 2
	}
	v, err := a.chosenVersion()
	if err != nil {
		return 2
	}
	if _, err := a.servizio(); err != nil {
		return 2
	}
	bersaglio := scanTarget(*img, *dir, *file, v)
	tmp, err := os.MkdirTemp("", "regia-ci-")
	if err != nil {
		a.errore("non riesco a creare la cartella temporanea: %v", err)
		return 2
	}
	defer os.RemoveAll(tmp)
	sbom, grype := filepath.Join(tmp, "sbom.cdx.json"), filepath.Join(tmp, "grype.json")
	// Con --sbom la SBOM c'è già (per esempio un inventario di versioni dichiarate): syft non serve.
	if *pronta != "" {
		sbom, bersaglio = *pronta, *pronta
	}

	if a.g.dry {
		a.scanDryRun(*pronta != "", bersaglio, sbom, grype)
		return 0
	}
	if u := a.runScanTools(*pronta != "", bersaglio, sbom, grype); u != 0 {
		return u
	}
	doc, err := readJSON(a, sbom)
	if err != nil {
		return 2
	}
	// Un SBOM senza componenti quasi sempre non è un progetto pulito: è una cartella vuota perché
	// il progetto non è arrivato dentro il contenitore. Inviarlo direbbe a Regia «0 vulnerabilità».
	var count struct {
		Components []json.RawMessage `json:"components"`
	}
	_ = json.Unmarshal(doc, &count)
	if len(count.Components) == 0 && !*vuoto {
		a.errore("syft non ha trovato nessun componente in %s: non invio niente, perché Regia leggerebbe «0 vulnerabilità». Se regia-ci gira in un contenitore, controlla che la cartella del progetto ci sia arrivata (ls). Se il progetto è davvero senza dipendenze, aggiungi --allow-empty.", bersaglio)
		return 2
	}
	if u := a.sendSBOM(doc, *digest); u != 0 {
		return u
	}
	rep, err := readJSON(a, grype)
	if err != nil {
		return 2
	}
	return a.sendVuln(rep, "grype", *ramo, *digest)
}

// countSources conta le sorgenti indicate: scan ne vuole esattamente una.
func countSources(sources ...string) int {
	n := 0
	for _, s := range sources {
		if s != "" {
			n++
		}
	}
	return n
}

// scanTarget dà il bersaglio di syft per immagine, cartella o file; con --sbom resta vuoto.
func scanTarget(img, dir, file, version string) string {
	switch {
	case img != "":
		if !haTag(img) {
			img += ":" + version
		}
		return "registry:" + img
	case dir != "":
		return "dir:" + dir
	case file != "":
		return "file:" + file
	}
	return ""
}

// scanDryRun stampa i comandi che scan lancerebbe, senza eseguirli.
func (a *app) scanDryRun(pronta bool, bersaglio, sbom, grype string) {
	if !pronta {
		fmt.Fprintf(a.out, "[dry-run] syft scan %s -o cyclonedx-json=%s\n", bersaglio, sbom)
	}
	fmt.Fprintf(a.out, "[dry-run] grype sbom:%s -o json --file %s\n", sbom, grype)
	fmt.Fprintln(a.out, "[dry-run] poi si inviano SBOM e vulnerabilità a Regia.")
}

// runScanTools lancia syft (se la SBOM non c'è già) e grype; restituisce 0 o il codice d'uscita.
func (a *app) runScanTools(pronta bool, bersaglio, sbom, grype string) int {
	strumenti := []string{"syft", "grype"}
	if pronta {
		strumenti = []string{"grype"}
	}
	for _, p := range strumenti {
		if _, err := a.cerca(p); err != nil {
			a.errore("%s non è nel PATH. Usa l'immagine ghcr.io/ivseb/regia-ci, che li contiene, oppure lancialo tu e invia i risultati con «regia-ci sbom» e «regia-ci vuln».", p)
			return 2
		}
	}
	if !pronta {
		fmt.Fprintf(a.err, "regia-ci: syft scan %s\n", bersaglio)
		if err := a.esegui("syft", "scan", bersaglio, "-o", "cyclonedx-json="+sbom); err != nil {
			a.errore("syft è fallito: %v", err)
			return 2
		}
	}
	fmt.Fprintln(a.err, "regia-ci: grype sbom:"+sbom)
	if err := a.esegui("grype", "sbom:"+sbom, "-o", "json", "--file", grype); err != nil {
		a.errore("grype è fallito: %v", err)
		return 2
	}
	return 0
}

// haTag dice se un riferimento a un'immagine ha già tag o digest (l'ultimo segmento, perché
// un registro può avere la porta: localhost:5000/app).
func haTag(img string) bool {
	ultimo := img[strings.LastIndex(img, "/")+1:]
	return strings.ContainsAny(ultimo, ":@")
}

// --- check -------------------------------------------------------------------------------

func (a *app) cmdCheck(args []string) int {
	fs := a.newFlagSet("check", false) // qui --url è il collegamento del controllo
	nome := fs.String("name", "", "")
	esito := fs.String("outcome", "", "")
	link := fs.String("url", "", "")
	modo := fs.String("mode", "block", "")
	fase := fs.String("stage", "", "")
	stato := fs.String("status", "completed", "")
	duration := fs.Int64("duration-ms", 0, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	if msg := normalizeCheck(nome, esito, modo, stato, *duration); msg != "" {
		a.errore("%s", msg)
		return 2
	}
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	if a.amb.Commit == "" {
		a.errore("non so quale commit sia: fuori da una CI riconosciuta serve git nel PATH, nella cartella del repository.")
		return 2
	}
	return a.sends("/api/v1/devsecops/check-runs", a.checkBody(svc, *nome, *modo, *esito, *link, *fase, *stato, *duration), false)
}

// normalizeCheck convalida le opzioni di check e completa stato ed esito; restituisce il messaggio d'errore, vuoto se vanno bene.
func normalizeCheck(nome, esito, modo, stato *string, duration int64) string {
	if duration < 0 || duration > 2592000000 {
		return "durata fuori intervallo"
	}
	if *stato != "completed" && *stato != "running" && *stato != "queued" {
		return "--status deve essere queued, running o completed."
	}
	if *stato != "completed" && *esito == "" {
		*esito = "running"
	}
	if *nome == "" {
		return "manca --name."
	}
	switch *esito {
	case "passed", "failed", "skipped":
	case "running":
		if *stato == "completed" {
			*stato = "running"
		}
	default:
		return "--outcome deve essere passed, failed, skipped o running."
	}
	switch *modo {
	case "off", "warn", "block":
	default:
		return "--mode deve essere off, warn o block."
	}
	return ""
}

// checkBody compone il corpo dell'esito di un controllo con i dati dell'ambiente riconosciuto.
func (a *app) checkBody(svc map[string]any, nome, modo, esito, link, fase, stato string, duration int64) map[string]any {
	url := primo(link, a.amb.Esecuzione)
	c := map[string]any{"name": nome, "mode": modo, "outcome": esito}
	if url != "" {
		c["url"] = url
	}
	if fase != "" {
		c["stage"] = fase
	}
	verdetto := "passed"
	if esito == "failed" {
		verdetto = "failed"
	}
	corpo := map[string]any{"format": formato, "service": svc, "commit": a.amb.Commit, "verdict": verdetto,
		"checks": []any{c}, "at": a.now()}
	if duration > 0 {
		corpo["duration_ms"] = duration
		c["duration_ms"] = duration
	}
	if stato != "completed" {
		corpo["status"] = stato
	}
	if a.amb.NumeroPR > 0 {
		corpo["pull_request"] = a.amb.NumeroPR
	}
	if a.amb.Destinazione != "" {
		corpo["target"] = a.amb.Destinazione
	}
	if r := primo(a.amb.Ramo, a.amb.Tag); r != "" {
		corpo["ref"] = r
	}
	if a.amb.IDRun != "" {
		corpo["run_id"] = a.amb.IDRun
	}
	if a.amb.Esecuzione != "" {
		corpo["url"] = a.amb.Esecuzione
	}
	return corpo
}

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
	altri := map[string]*string{"rework_for": fs.String("rework-for", "", ""), "url": fs.String("address", "", ""), "change_number": fs.String("change", "", ""),
		"requested_by": fs.String("requested-by", "", ""), "approved_by": fs.String("approved-by", "", ""), "approved_at": fs.String("approved-at", "", ""),
		"health": fs.String("health", "", ""), "note": fs.String("note", "", ""), "branch": fs.String("branch", "", "")}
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
			Label, Status, Message, URL string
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

// --- commits -----------------------------------------------------------------------------

func (a *app) cmdCommits(args []string) int {
	fs := a.newFlagSet("commits", true)
	da := fs.String("since", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	if a.git == nil {
		a.errore("git non c'è: «commits» legge la storia con git log.")
		return 2
	}
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	gl := []string{"log", "--format=%H%x1f%an%x1f%aI%x1f%B%x1e"}
	if *da != "" {
		gl = append(gl, *da+"..HEAD")
	} else {
		gl = append(gl, "-n", "200")
	}
	out, err := a.git(gl...)
	if err != nil {
		a.errore("git log è fallito (git è nel PATH e siamo dentro il repository? in una CI serve la storia completa, per esempio fetch-depth: 0): %v", err)
		return 2
	}
	var elenco []map[string]any
	for _, blocco := range strings.Split(out, "\x1e") {
		blocco = strings.TrimLeft(blocco, "\r\n")
		if strings.TrimSpace(blocco) == "" {
			continue
		}
		campi := strings.SplitN(blocco, "\x1f", 4)
		if len(campi) < 4 {
			continue
		}
		c := map[string]any{"sha": campi[0], "author": campi[1], "at": campi[2], "message": strings.TrimSpace(campi[3])}
		if a.amb.Ramo != "" {
			c["branch"] = a.amb.Ramo
		}
		if u := a.urlCommit(campi[0]); u != "" {
			c["url"] = u
		}
		elenco = append(elenco, c)
	}
	if len(elenco) == 0 {
		fmt.Fprintln(a.out, "Nessun commit da inviare.")
		return 0
	}
	const lotto = 500
	for i := 0; i < len(elenco); i += lotto {
		fine := min(i+lotto, len(elenco))
		corpo := map[string]any{"format": formato, "service": svc, "commits": elenco[i:fine]}
		if u := a.sends("/api/v1/devsecops/commits", corpo, false); u != 0 {
			return u
		}
	}
	return 0
}

func (a *app) urlCommit(sha string) string {
	if a.amb.RepoURL == "" {
		return ""
	}
	switch a.amb.Provider {
	case "github", "gitea":
		return a.amb.RepoURL + "/commit/" + sha
	case "gitlab":
		return a.amb.RepoURL + "/-/commit/" + sha
	case "bitbucket":
		return a.amb.RepoURL + "/commits/" + sha
	}
	return ""
}

// --- op-status ---------------------------------------------------------------------------

func (a *app) cmdOpStatus(args []string) int {
	fs := a.newFlagSet("op-status", true)
	stato := fs.String("status", "", "")
	dettaglio := fs.String("detail", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	switch *stato {
	case "running", "succeeded", "failed":
	default:
		a.errore("--status deve essere running, succeeded o failed.")
		return 2
	}
	if a.g.operazione == "" {
		fmt.Fprintln(a.out, "Nessuna operazione di Regia (REGIA_OPERATION è vuota): non faccio niente.")
		return 0
	}
	corpo := map[string]any{"status": *stato}
	if a.amb.Esecuzione != "" {
		corpo["url"] = a.amb.Esecuzione
	}
	if *dettaglio != "" {
		corpo["detail"] = *dettaglio
	}
	r, err := a.sendJSON("/api/v1/devsecops/ops/requests/"+pathEscape(a.g.operazione)+"/status", corpo, false)
	if err != nil {
		return 2
	}
	if r != nil {
		fmt.Fprintf(a.out, "Regia: operazione %s «%s»\n", a.g.operazione, *stato)
	}
	return 0
}

// --- inventory ---------------------------------------------------------------------------

// cmdUpdates manda a Regia l'elenco COMPLETO degli aggiornamenti delle dipendenze del servizio
// (le pull request aperte dal robot e, con dependencyDashboardApproval, quelle ancora da
// approvare: state pending_approval). Il file è un array JSON con i campi del contratto, passati
// così come sono. Regia chiude gli aggiornamenti che mancano: un array vuoto chiude tutti
// quelli aperti, e si invia solo con --allow-empty.
func (a *app) cmdUpdates(args []string) int {
	fs := a.newFlagSet("updates", true)
	file := fs.String("file", "", "")
	engine := fs.String("engine", "renovate", "")
	vuoto := fs.Bool("allow-empty", false, "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	dati, err := leggi(a, *file)
	if err != nil {
		return 2
	}
	var voci []json.RawMessage
	if err := json.Unmarshal(dati, &voci); err != nil {
		a.errore("%s deve essere un array JSON di aggiornamenti: %v", *file, err)
		return 2
	}
	if len(voci) == 0 && !*vuoto {
		a.errore("l'elenco in %s è vuoto: non invio niente, perché Regia chiuderebbe tutti gli aggiornamenti aperti del servizio. Se non ce ne sono davvero, aggiungi --allow-empty.", *file)
		return 2
	}
	if voci == nil {
		voci = []json.RawMessage{}
	}
	svc, err := a.servizio()
	if err != nil {
		return 2
	}
	return a.sends("/api/v1/devsecops/dependency-updates", map[string]any{"format": formato, "service": svc, "engine": *engine,
		"at": a.now(), "updates": voci}, false)
}

// cmdInventory dichiara a Regia l'elenco completo dei servizi che un repository gestisce (un
// repository infrastrutturale, GitOps, un monorepo di deploy). Regia tiene l'elenco allineato:
// crea i nuovi, archivia quelli che non sono più dichiarati, ripristina quelli che tornano.
// Il file ha un servizio per riga (righe vuote e «#» si saltano). Colonne separate da tab: la 1ª è
// il nome del servizio; la 2ª e la 3ª (versione, numero di componenti) si ignorano; la 4ª è il
// titolo dell'applicazione e la 5ª il suo codice (facoltative, contano con --create-applications).
// Con --create-applications ogni servizio diventa un'applicazione del catalogo, di terze parti se
// non si dice altro con --origin.
func (a *app) cmdInventory(args []string) int {
	fs := a.newFlagSet("inventory", true)
	fonte := fs.String("source", "", "")
	file := fs.String("file", "", "")
	creaApp := fs.Bool("create-applications", false, "")
	origine := fs.String("origin", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	if *origine != "" && !*creaApp {
		a.errore("--origin vale solo con --create-applications.")
		return 2
	}
	if *file == "" {
		a.errore("inventory vuole --file con l'elenco dei servizi, uno per riga.")
		return 2
	}
	f := primo(*fonte, a.amb.Repository)
	if f == "" {
		a.errore("non so come si chiama l'inventario: aggiungi --source (di solito il nome del repository).")
		return 2
	}
	dati, err := leggi(a, *file)
	if err != nil {
		return 2
	}
	servizi := a.inventoryServices(string(dati), *creaApp)
	// Un elenco vuoto quasi sempre è un file letto male: Regia archivierebbe tutto. Non si invia.
	if len(servizi) == 0 {
		a.errore("l'elenco in %s è vuoto: non invio niente, perché Regia archivierebbe tutti i servizi di «%s».", *file, f)
		return 2
	}
	corpo := map[string]any{"format": formato, "source": f, "services": servizi}
	if *creaApp {
		corpo["create_applications"] = true
		if *origine != "" {
			corpo["origin"] = *origine
		}
	}
	r, err := a.sendJSON("/api/v1/devsecops/service-inventories", corpo, false)
	if err != nil {
		return 2
	}
	if r == nil {
		return 0
	}
	a.printInventoryReport(f, r.Corpo)
	return 0
}

// inventoryServices legge le righe del file di inventario saltando vuote, commenti e doppioni.
func (a *app) inventoryServices(dati string, creaApp bool) []map[string]any {
	servizi, visti := []map[string]any{}, map[string]bool{}
	for _, riga := range strings.Split(dati, "\n") {
		col := strings.Split(riga, "\t")
		nome := strings.TrimSpace(col[0])
		if nome == "" || strings.HasPrefix(nome, "#") || visti[strings.ToLower(nome)] {
			continue
		}
		visti[strings.ToLower(nome)] = true
		s := map[string]any{"name": nome}
		if a.amb.Repository != "" {
			s["repository"] = a.amb.Repository
		}
		if a.amb.Provider != "" {
			s["provider"] = a.amb.Provider
		}
		if a.amb.RepoURL != "" {
			s["url"] = a.amb.RepoURL
		}
		if a.g.applicazion != "" {
			s["application"] = a.g.applicazion
		}
		if creaApp {
			if len(col) > 3 && strings.TrimSpace(col[3]) != "" {
				s["application_name"] = strings.TrimSpace(col[3])
			}
			if len(col) > 4 && strings.TrimSpace(col[4]) != "" {
				s["application"] = strings.TrimSpace(col[4])
			}
		}
		servizi = append(servizi, s)
	}
	return servizi
}

// printInventoryReport stampa l'esito dell'allineamento dell'inventario, una riga per ogni gruppo non vuoto.
func (a *app) printInventoryReport(f string, corpo []byte) {
	var d struct {
		Declared                    int
		Created, Restored, Archived []string
		ApplicationsCreated         []string `json:"applications_created"`
		ApplicationsRetired         []string `json:"applications_retired"`
		ApplicationsRestored        []string `json:"applications_restored"`
	}
	_ = json.Unmarshal(corpo, &d)
	fmt.Fprintf(a.out, "Regia: inventario «%s», %d servizi dichiarati\n", f, d.Declared)
	for _, v := range []struct {
		che  string
		nomi []string
	}{{"nuovi", d.Created}, {"ripristinati", d.Restored}, {"archiviati perché non più dichiarati", d.Archived},
		{"applicazioni create", d.ApplicationsCreated}, {"applicazioni ritirate (senza più servizi)", d.ApplicationsRetired}, {"applicazioni di nuovo in esercizio", d.ApplicationsRestored}} {
		if len(v.nomi) > 0 {
			fmt.Fprintf(a.out, "  %s: %s\n", v.che, strings.Join(v.nomi, ", "))
		}
	}
}
