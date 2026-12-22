package release

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/gate"
	"regia/internal/modules/devsecops/internal/releasesql"
)

// Regola del gate «tests»: i test del numero di change, dalle tabelle generiche dei test (test
// set di ALM, cicli della gestione dei test di Regia, storico importato). Contano i test set del
// change che sono dell'applicazione del rilascio o di nessuna applicazione (unità non ancora
// confermata): un change con più applicazioni non blocca un'applicazione per i test di
// un'altra. Contano solo le origini dello strumento dei test scelto (test_origin_counts).

// severities dalla gravità indicata in su.
func severitiesFrom(sev string) []string {
	all := []string{"critical", "high", "medium", "low", ""}
	for i, s := range all {
		if s == sev {
			if sev == "low" {
				return all // da «bassa» in su conta anche la gravità sconosciuta
			}
			return all[:i+1]
		}
	}
	return nil
}

var sevLabel = map[string]string{"critical": "critici", "high": "critici o alti", "medium": "di gravità media o superiore", "low": "di qualunque gravità"}

// RuleTests valuta la regola «test» del cancello sui test dei change collegati alla richiesta;
// fallisce se mancano risultati quando la regola li richiede.
func (s *Service) RuleTests(ctx context.Context, tx pgx.Tx, g *gate.GateCtx, r gate.GateRule) ([]gate.GateReason, error) {
	var p gate.TestsParams
	if err := gate.StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	numbers, err := gate.ChangeNumbers(ctx, tx, g)
	if err != nil {
		return nil, err
	}
	if len(numbers) == 0 {
		if p.RequireResults {
			return []gate.GateReason{g.Reason(r, "fail", "Nessun numero di change: servono i test del change.", "")}, nil
		}
		return []gate.GateReason{g.Reason(r, "pass", "Nessun numero di change: la regola non si applica.", "")}, nil
	}
	label := numbers[0]
	link := s.Link("/change/" + url.PathEscape(label) + "/certification")
	row, err := releasesql.New(tx).GateTestCounts(ctx, releasesql.GateTestCountsParams{Numbers: numbers, ApplicationID: g.AppID})
	if err != nil {
		return nil, err
	}
	c := testCounts{planned: int(row.Planned), passed: int(row.Passed), failed: int(row.Failed), blocked: int(row.Blocked), notCompleted: int(row.NotCompleted), noRun: int(row.NoRun), na: int(row.Na)}
	sets := int(row.Sets)
	if c.planned == 0 {
		msg := fmt.Sprintf("Nessun test per il change %s: controlla il numero di change nei test set di ALM o nei cicli di test, e lo strumento dei test scelto.", label)
		if p.RequireResults {
			return []gate.GateReason{g.Reason(r, "fail", msg, link)}, nil
		}
		return []gate.GateReason{g.Reason(r, "pass", fmt.Sprintf("Nessun test per il change %s: la regola non si applica.", label), link)}, nil
	}
	base := c.planned - c.na
	pct := 0
	if base > 0 {
		pct = c.executed() * 100 / base
	}
	problems := testCountProblems(c, p, base, pct)
	open := 0
	if sevs := severitiesFrom(p.DefectsSeverity); sevs != nil {
		defects, err := releasesql.New(tx).GateOpenDefects(ctx, releasesql.GateOpenDefectsParams{Numbers: numbers, Severities: sevs})
		if err != nil {
			return nil, err
		}
		open = int(defects)
		if open > p.MaxOpenDefects {
			problems = append(problems, fmt.Sprintf("%d difetti aperti %s (tollerati %d)", open, sevLabel[p.DefectsSeverity], p.MaxOpenDefects))
		}
	}
	summary := fmt.Sprintf("Change %s: %d test in %d test set, eseguiti %d (%d%%), superati %d, falliti %d, bloccati %d, non eseguiti %d",
		label, c.planned, sets, c.executed(), pct, c.passed, c.failed, c.blocked, c.noRun+c.notCompleted)
	if base == 0 {
		summary = fmt.Sprintf("Change %s: nessun caso applicabile su %d pianificati", label, c.planned)
	}
	if p.DefectsSeverity != "" {
		summary += fmt.Sprintf(", difetti aperti %s %d", sevLabel[p.DefectsSeverity], open)
	}
	if len(problems) > 0 {
		return []gate.GateReason{g.Reason(r, "fail", summary+". Non va: "+strings.Join(problems, "; ")+".", link)}, nil
	}
	return []gate.GateReason{g.Reason(r, "pass", summary+".", link)}, nil
}

// testCountProblems elenca i motivi per cui i conteggi dei test non rispettano i limiti della regola.
func testCountProblems(c testCounts, p gate.TestsParams, base, pct int) []string {
	var problems []string
	if c.failed > p.MaxFailed {
		problems = append(problems, fmt.Sprintf("%d falliti (tollerati %d)", c.failed, p.MaxFailed))
	}
	if p.MaxBlocked != nil && c.blocked > *p.MaxBlocked {
		problems = append(problems, fmt.Sprintf("%d bloccati (tollerati %d)", c.blocked, *p.MaxBlocked))
	}
	if base == 0 && (p.RequireResults || p.MinExecutedPct > 0) {
		problems = append(problems, "nessun caso applicabile")
	} else if pct < p.MinExecutedPct {
		problems = append(problems, fmt.Sprintf("eseguiti il %d%% (minimo %d%%)", pct, p.MinExecutedPct))
	}
	return problems
}
