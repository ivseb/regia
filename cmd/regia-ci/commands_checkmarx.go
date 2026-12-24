package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"regia/internal/modules/devsecops/checkmarx"
	"regia/internal/modules/devsecops/contract/result"
)

// cmdCheckmarx invia i risultati di una scansione di Checkmarx One, letti dal file JSON che scrive il suo programma.
// Regia non si collega a Checkmarx: la pipeline che ha già lanciato la scansione porta anche i risultati.
func (a *app) cmdCheckmarx(args []string) int {
	fs := a.newFlagSet("checkmarx", true)
	file := fs.String("file", "", "")
	types := fs.String("types", "", "")
	branch := fs.String("branch", "", "")
	if ok, u := a.parse(fs, args); !ok {
		return u
	}
	kinds := elenco(*types)
	for _, k := range kinds {
		if !slices.Contains(checkmarx.Kinds, k) {
			a.errore("--types accetta %s, non %q.", strings.Join(checkmarx.Kinds, ", "), k)
			return 2
		}
	}
	b, err := leggi(a, *file)
	if err != nil {
		return 2
	}
	d, ignored, err := checkmarx.Parse(b, kinds, time.Now().UTC())
	if err != nil {
		if errors.Is(err, checkmarx.ErrFormat) {
			a.errore("%s non è il JSON dei risultati di Checkmarx One: serve il formato «json» del suo programma.", *file)
		} else {
			a.errore("%s: %v", *file, err)
		}
		return 2
	}
	if len(d.Kinds) == 0 {
		a.errore("%s non ha risultati e non so quali analisi siano state fatte: con --types (per esempio %s) dico a Regia che non hanno trovato niente.",
			*file, strings.Join(checkmarx.Kinds, ","))
		return 2
	}
	if len(kinds) == 0 {
		fmt.Fprintf(a.err, "regia-ci: invio solo i tipi con almeno un risultato (%s). Con --types un tipo senza più problemi si chiude anche in Regia.\n", strings.Join(d.Kinds, ", "))
	}
	if ignored > 0 {
		fmt.Fprintf(a.err, "regia-ci: %d risultati di tipi che Regia non tiene, saltati.\n", ignored)
	}
	return a.sendDelivery(d, *branch)
}

// sendDelivery invia una consegna per tipo. Una che non arriva non ferma le altre.
func (a *app) sendDelivery(d *checkmarx.Delivery, branch string) int {
	code := 0
	for _, r := range d.Reports() {
		if u := a.sendVuln(vulnData{list: r.Vulnerabilities}, r.Scanner, branch, ""); u != 0 {
			code = u
		}
	}
	for _, s := range d.Scans() {
		if u := a.sendFindings(s.Category, s.Scanner, branch, "findings", append([]result.CodeFinding{}, s.Findings...)); u != 0 {
			code = u
		}
	}
	return code
}
