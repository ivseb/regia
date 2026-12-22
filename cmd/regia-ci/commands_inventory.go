package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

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
