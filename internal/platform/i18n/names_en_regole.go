package i18n

// Nomi di sistema delle regole tra richiesta e progetto (engine/collegati.go, modules/projects/regole_collegati.go): in un file
// a parte, così chi lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Cambia fase agli elementi collegati": "Change phase of the linked elements",
		"Porta gli elementi collegati (il progetto di una richiesta, la richiesta d'origine di un progetto) in una fase, indicata per nome " +
			"o per significato (significato:esecuzione). Chi non può fare quel passaggio è saltato, e la cronologia lo dice.": "Moves the linked elements (a request's project, a project's origin request) to a phase, given by name " +
			"or by meaning (significato:esecuzione). Those that cannot make that step are skipped, and the history says so.",
		"Fase di arrivo (nome, o significato:<chiave>)": "Target phase (name, or significato:<key>)",
		"Crea il progetto dalla richiesta":              "Create the project from the request",
		"Sulla richiesta: la fa diventare un progetto, con i dati, i ruoli e gli impatti come per la creazione a mano. " +
			"Se la richiesta ha già un progetto, o non è ancora approvata, non fa nulla.": "On the request: turns it into a project, with its data, roles and impacts as in manual creation. " +
			"If the request already has a project, or is not yet approved, it does nothing.",
		"Registra il progetto nel portafoglio": "Register the project in the portfolio",
		"Sul progetto nato senza richiesta: crea la richiesta d'origine (titolo e descrizione del progetto, stessa unità e stesso sponsor se ci sono), " +
			"la collega al progetto e la lascia nella fase iniziale. Se il progetto ha già una richiesta, non fa nulla.": "On a project born without a request: creates the origin request (the project's title and description, same unit and same sponsor if any), " +
			"links it to the project and leaves it in the initial phase. If the project already has a request, it does nothing.",
		"Progetti della richiesta già partiti (in esecuzione, in chiusura o chiusi)":           "Projects of the request already started (in progress, closing or closed)",
		"Progetti della richiesta ancora aperti (né chiusi né annullati)":                      "Projects of the request still open (neither closed nor cancelled)",
		"Progetti della richiesta annullati":                                                   "Cancelled projects of the request",
		"Costo pianificato del progetto (euro: la somma delle stime di costo delle sue parti)": "Planned cost of the project (euro: the sum of the cost estimates of its parts)",
		"Parti del progetto che la loro area non ha ancora accettato":                          "Parts of the project not yet accepted by their area",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
