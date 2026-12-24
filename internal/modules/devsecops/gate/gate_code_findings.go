package gate

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/gatesql"
)

// Regola del gate «code_findings» (Rilievi del codice): segreti, difetti del codice, configurazioni e licenze trovati
// dagli analizzatori nella versione da installare. La regola «vulnerabilities» conta solo le CVE delle librerie: senza
// questa, una password nel codice non ferma nessun rilascio. Ciò che una persona ha accettato o escluso non conta.

// RuleCodeFindings è il tipo di regola.
const RuleCodeFindings = "code_findings"

type codeFindingsParams struct {
	Categories  []string `json:"categories"`   // secret | code | config | license
	Severity    string   `json:"severity"`     // critical | high (critici e alti) | medium
	Max         int      `json:"max"`          // quanti se ne tollerano, per categoria
	RequireScan bool     `json:"require_scan"` // senza l'analisi di questa versione il gate fallisce
	ValidOnly   bool     `json:"valid_only"`   // dei segreti contano solo quelli che funzionano ancora
}

var codeCategories = []string{"secret", "code", "config", "license"}

func normCodeFindingsParams(r GateRule, bad ruleBadFunc) (any, error) {
	var p codeFindingsParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, bad("parametri non validi")
	}
	if len(p.Categories) == 0 {
		return nil, bad("scegli almeno un tipo di rilievo")
	}
	for _, c := range p.Categories {
		if !slices.Contains(codeCategories, c) {
			return nil, bad("i tipi di rilievo sono secret, code, config e license")
		}
	}
	p.ValidOnly = p.ValidOnly && slices.Contains(p.Categories, "secret")
	p.Categories = slices.DeleteFunc(slices.Clone(codeCategories), func(c string) bool { return !slices.Contains(p.Categories, c) })
	if _, ok := severitiesFrom[p.Severity]; !ok {
		return nil, bad("la gravità è critical (critici), high (critici e alti) o medium (critici, alti e medi)")
	}
	if p.Max < 0 || p.Max > 100000 {
		return nil, bad("il numero tollerato va da 0 a 100000")
	}
	return p, nil
}

var severitiesFrom = map[string][]string{"critical": {"critical"}, "high": {"critical", "high"}, "medium": {"critical", "high", "medium"}}

// codeFindingsText: le frasi di una categoria (uno, tanti, analisi mancante).
var codeFindingsText = map[string][3]string{
	"secret":  {"%s: 1 segreto nel codice da togliere.", "%s: %d segreti nel codice da togliere.", "%s: su questa versione non è stata fatta la ricerca di segreti nel codice."},
	"code":    {"%s: 1 difetto di sicurezza nel codice da correggere.", "%s: %d difetti di sicurezza nel codice da correggere.", "%s: su questa versione non è stata fatta l'analisi del codice."},
	"config":  {"%s: 1 configurazione insicura da correggere.", "%s: %d configurazioni insicure da correggere.", "%s: su questa versione non è stato fatto il controllo delle configurazioni."},
	"license": {"%s: 1 licenza non ammessa da sistemare.", "%s: %d licenze non ammesse da sistemare.", "%s: su questa versione non è stato fatto il controllo delle licenze."},
}

func (s *Service) ruleCodeFindings(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p codeFindingsParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, engine.Invalid("params", "parametri non validi")
	}
	link := s.elementLinkOf("application", g.app.Key, "production")
	if len(g.svcIDs) == 0 {
		return []GateReason{g.Reason(r, map[bool]string{true: "fail", false: "pass"}[p.RequireScan], "Nessun servizio sulla pipeline: non c'è un'analisi del codice.", link)}, nil
	}
	// La versione chiesta vale per un solo servizio: per più servizi insieme si guarda l'ultima analizzata di ciascuno.
	version, commit := "", ""
	if len(g.svcIDs) == 1 {
		version, commit = g.in.Version, g.in.Commit
	}
	out := []GateReason{}
	for _, id := range g.svcIDs {
		rows, err := gatesql.New(tx).CodeFindingsOfVersion(ctx, gatesql.CodeFindingsOfVersionParams{ServiceID: id, Categories: p.Categories, Version: version, Commit: commit, Severities: severitiesFrom[p.Severity], ValidOnly: p.ValidOnly})
		if err != nil {
			return nil, err
		}
		found := map[string]int{}
		for _, c := range rows {
			found[c.Category] = int(c.Findings)
		}
		out = append(out, codeFindingsReasons(g, r, p, g.svcName[id], link, found)...)
	}
	if len(out) == 0 {
		out = append(out, g.Reason(r, "pass", "Nessun rilievo del codice oltre la soglia.", link))
	}
	return out, nil
}

// codeFindingsReasons sono i motivi di un servizio: ciò che supera la soglia e, se l'analisi è obbligatoria, ciò che manca.
func codeFindingsReasons(g *GateCtx, r GateRule, p codeFindingsParams, service, link string, found map[string]int) []GateReason {
	var out []GateReason
	for _, c := range p.Categories {
		n, scanned := found[c]
		text := codeFindingsText[c]
		switch {
		case !scanned && p.RequireScan:
			out = append(out, g.Reason(r, "fail", fmt.Sprintf(text[2], service), link))
		case n > p.Max && n == 1:
			out = append(out, g.Reason(r, "fail", fmt.Sprintf(text[0], service), link))
		case n > p.Max:
			out = append(out, g.Reason(r, "fail", fmt.Sprintf(text[1], service, n), link))
		}
	}
	return out
}
