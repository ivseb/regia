package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

const formato = "regia.devsecops/v1"

func (a *app) comandi() map[string]func([]string) int {
	return map[string]func([]string) int{
		"info": a.cmdInfo, "sbom": a.cmdSBOM, "vuln": a.cmdVuln, "scan": a.cmdScan, "check": a.cmdCheck,
		"release": a.cmdRelease, "deploy": a.cmdDeploy, "gate": a.cmdGate, "junit": a.cmdJUnit,
		"commits": a.cmdCommits, "op-status": a.cmdOpStatus, "inventory": a.cmdInventory, "updates": a.cmdUpdates,
		"branch": a.cmdBranch, "findings": a.cmdFindings, "analyze": a.cmdAnalyze, "checkmarx": a.cmdCheckmarx, "external": a.cmdExternal,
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
