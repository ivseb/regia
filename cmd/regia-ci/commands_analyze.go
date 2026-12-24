package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// analysis è un'analisi del codice sorgente: lo strumento che la fa e la categoria con cui Regia la riceve.
type analysis struct {
	kind, category, tool, label string
}

var analyses = []analysis{
	{"secrets", "secret", "2ms", "segreti nel codice"},
	{"config", "config", "kics", "configurazioni"},
	{"code", "code", "opengrep", "errori nel codice"},
}

// skipped sono le cartelle che non sono codice del progetto.
var skipped = []string{".git", "node_modules", "vendor"}

type analyzeOptions struct {
	dir, rules, branch string
	validate, explicit bool
}

// cmdAnalyze cerca segreti, configurazioni sbagliate ed errori nel codice, e manda ciò che trova. Ogni analisi va per
// conto suo: se una fallisce le altre arrivano lo stesso, e l'uscita dice che qualcosa manca.
func (a *app) cmdAnalyze(args []string) int {
	fs := a.newFlagSet("analyze", true)
	var o analyzeOptions
	fs.StringVar(&o.dir, "dir", ".", "")
	fs.StringVar(&o.rules, "rules", "", "")
	fs.StringVar(&o.branch, "branch", "", "")
	fs.BoolVar(&o.validate, "validate-secrets", false, "")
	only := fs.String("only", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	chosen, err := a.chooseAnalyses(elenco(*only))
	if err != nil {
		return 2
	}
	o.explicit = *only != ""
	if err := a.sourceDir(&o); err != nil {
		return 2
	}
	if _, err := a.servizio(); err != nil {
		return 2
	}
	done, failed := 0, false
	for _, x := range chosen {
		switch ran, err := a.analyzeOne(x, o); {
		case err != nil:
			failed = true
		case ran:
			done++
		}
	}
	if failed {
		return 2
	}
	if done == 0 {
		a.errore("nessuna analisi fatta: gli strumenti sono nell'immagine ghcr.io/ivseb/regia-ci:analyze.")
		return 2
	}
	return 0
}

func (a *app) chooseAnalyses(only []string) ([]analysis, error) {
	if len(only) == 0 {
		return analyses, nil
	}
	out := []analysis{}
	for _, k := range only {
		i := slices.IndexFunc(analyses, func(x analysis) bool { return x.kind == k })
		if i < 0 {
			return nil, a.fallito("--only accetta secrets, config e code, non %q.", k)
		}
		out = append(out, analyses[i])
	}
	return out, nil
}

// sourceDir rende assoluta la cartella e controlla che ci sia qualcosa: su una cartella vuota Regia leggerebbe
// «nessun problema» e chiuderebbe tutto ciò che è aperto.
func (a *app) sourceDir(o *analyzeOptions) error {
	dir, err := filepath.Abs(o.dir)
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return a.fallito("non trovo la cartella %s: %v", o.dir, err)
	}
	o.dir = dir
	found := errors.New("trovato")
	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && slices.Contains(skipped, d.Name()):
			return filepath.SkipDir
		case !d.IsDir():
			return found
		}
		return nil
	})
	if errors.Is(err, found) {
		return nil
	}
	if err != nil {
		return a.fallito("non riesco a leggere %s: %v", o.dir, err)
	}
	return a.fallito("%s è vuota: non invio niente, perché Regia leggerebbe «nessun problema». Se regia-ci gira in un contenitore, controlla che il progetto ci sia arrivato (ls).", o.dir)
}

// analyzeOne lancia uno strumento e invia il risultato. ran è false se l'analisi si salta perché manca lo strumento o,
// per il codice, le regole; se però l'ha chiesta chi lancia il comando, è un errore.
func (a *app) analyzeOne(x analysis, o analyzeOptions) (ran bool, err error) {
	why := ""
	if x.kind == "code" && o.rules == "" {
		why = "mancano le regole: indica un file, una cartella o un indirizzo con --rules"
	} else if _, err := a.cerca(x.tool); err != nil && !a.g.dry {
		why = x.tool + " non è nel PATH: usa l'immagine ghcr.io/ivseb/regia-ci:analyze"
	}
	if why != "" {
		if o.explicit {
			return false, a.fallito("%s: %s.", x.label, why)
		}
		fmt.Fprintf(a.err, "regia-ci: %s, analisi saltata: %s.\n", x.label, why)
		return false, nil
	}
	tmp, err := os.MkdirTemp("", "regia-ci-")
	if err != nil {
		return false, a.fallito("non riesco a creare la cartella temporanea: %v", err)
	}
	defer os.RemoveAll(tmp)
	report, args := toolCommand(x, o, tmp)
	if a.g.dry {
		fmt.Fprintf(a.out, "[dry-run] %s %s\n", x.tool, strings.Join(args, " "))
		return true, nil
	}
	fmt.Fprintf(a.err, "regia-ci: %s, cerco con %s\n", x.label, x.tool)
	if err := a.esegui(x.tool, args...); err != nil {
		return false, a.fallito("%s: %s è fallito: %v", x.label, x.tool, err)
	}
	b, err := leggi(a, report)
	if err != nil {
		return false, err
	}
	rep, err := a.codeReport(report, b)
	if err != nil {
		return false, err
	}
	relativePaths(rep, o.dir)
	fmt.Fprintf(a.err, "regia-ci: %s, %d da inviare\n", x.label, countResults(b))
	if a.sendFindings(x.category, x.tool, o.branch, "report", rep) != 0 {
		return false, errAlreadyTold
	}
	return true, nil
}

var errAlreadyTold = errors.New("errore già scritto")

// toolCommand dà gli argomenti dello strumento e il file in cui scrive il risultato. Trovare qualcosa non è un errore:
// chi ferma la pipeline è il gate di Regia, con le sue regole e le sue eccezioni.
func toolCommand(x analysis, o analyzeOptions, tmp string) (report string, args []string) {
	switch x.kind {
	case "secrets":
		report = filepath.Join(tmp, "secrets.sarif")
		// Senza --disable-console-report 2ms scrive i segreti, in chiaro, nel registro della pipeline.
		args = []string{"filesystem", "--path", o.dir, "--report-path", report, "--disable-console-report", "--ignore-on-exit", "results"}
		for _, d := range skipped {
			args = append(args, "--ignore-pattern", d)
		}
		if o.validate {
			args = append(args, "--validate")
		}
	case "config":
		report = filepath.Join(tmp, "config.json")
		args = []string{"scan", "-p", o.dir, "-o", tmp, "--output-name", "config", "--report-formats", "json", "--no-progress", "--silent", "--ignore-on-exit", "results"}
		for _, d := range skipped {
			args = append(args, "--exclude-paths", filepath.Join(o.dir, d))
		}
	default:
		report = filepath.Join(tmp, "code.sarif")
		args = []string{"scan", "--config", o.rules, "--sarif", "--output", report, "--quiet"}
		for _, d := range skipped {
			args = append(args, "--exclude", d)
		}
		args = append(args, o.dir)
	}
	return report, args
}

// codeReport legge il risultato di un'analisi del codice, SARIF o JSON di KICS, senza i pezzi di codice.
func (a *app) codeReport(file string, b []byte) (rep any, err error) {
	var kind struct {
		Runs []json.RawMessage `json:"runs"`
		KICS string            `json:"kics_version"`
	}
	if json.Unmarshal(b, &kind) != nil || json.Unmarshal(b, &rep) != nil || kind.Runs == nil && kind.KICS == "" {
		return nil, a.fallito("%s deve essere un file SARIF (un JSON con «runs») o il JSON di KICS.", file)
	}
	withoutText(rep)
	return rep, nil
}

// relativePaths riscrive i percorsi dei file a partire dalla cartella analizzata: gli strumenti li danno assoluti o a
// partire da dove girano, e lo stesso problema cambierebbe nome a ogni macchina.
func relativePaths(v any, root string) {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range []string{"uri", "file_name"} {
			if s, ok := x[k].(string); ok {
				x[k] = relativePath(s, root)
			}
		}
		for _, y := range x {
			relativePaths(y, root)
		}
	case []any:
		for _, y := range x {
			relativePaths(y, root)
		}
	}
}

func relativePath(p, root string) string {
	abs, err := filepath.Abs(strings.TrimPrefix(p, "file://"))
	if err != nil {
		return p
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return p
	}
	return filepath.ToSlash(rel)
}

func countResults(b []byte) int {
	var rep struct {
		Runs []struct {
			Results []json.RawMessage `json:"results"`
		} `json:"runs"`
		Queries []struct {
			Files []json.RawMessage `json:"files"`
		} `json:"queries"`
	}
	_ = json.Unmarshal(b, &rep)
	n := 0
	for _, r := range rep.Runs {
		n += len(r.Results)
	}
	for _, q := range rep.Queries {
		n += len(q.Files)
	}
	return n
}
