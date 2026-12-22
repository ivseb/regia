package main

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
