package gate

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/i18n"
)

// Regola del gate «acceptance» («UAT firmato»): per l'applicazione e la versione del rilascio c'è un ciclo di test di tipo accettazione firmato dal business. Legge le tabelle dei test con le sue
// query: il modulo dei test dipende da questo (connettore ALM), non il contrario.

// acceptanceParams: i tipi di ciclo che valgono come accettazione; vuoto = solo «accettazione».
type acceptanceParams struct {
	Kinds []string `json:"kinds"`
	// When: condizione sui fatti dell'applicazione, del change, della richiesta e del suo progetto (per esempio
	// -classe_change: Emergenza); vuota = sempre.
	When string `json:"when,omitempty"`
}

var acceptanceKinds = []string{"system", "integration", "acceptance", "regression", "performance", "security"}

func (p acceptanceParams) kinds() []string {
	if len(p.Kinds) == 0 {
		return []string{"acceptance"}
	}
	return p.Kinds
}

func (s *Service) ruleAcceptance(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p acceptanceParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	what := acceptanceSubject(g)
	if reasons, err := s.acceptanceNotRequired(ctx, tx, g, r, p.When); err != nil || reasons != nil {
		return reasons, err
	}
	// Un'altra modifica appartenente alla stessa richiesta non è un alias.
	scope := *g
	if plan.NormChange(g.in.Change) != "" {
		scope.reqID = ""
	}
	numbers, err := ChangeNumbers(ctx, tx, &scope)
	if err != nil {
		return nil, err
	}
	if numbers == nil {
		numbers = []string{}
	}
	link := s.acceptanceCyclesLink(g, p, numbers)
	if strings.TrimSpace(g.in.Version) == "" {
		return []GateReason{g.Reason(r, "fail", "Indica la versione per verificare la firma UAT di "+what+".", link)}, nil
	}
	if planned, err := plannedAcceptance(ctx, tx, g, r, link, numbers); err != nil || planned != nil {
		return planned, err
	}
	gq := gatesql.New(tx)
	cycle, err := gq.AcceptanceCycle(ctx, gatesql.AcceptanceCycleParams{Kinds: p.kinds(), AppID: g.AppID, Version: g.in.Version, Numbers: numbers})
	if err == pgx.ErrNoRows {
		return []GateReason{g.Reason(r, "fail", fmt.Sprintf("Manca l'accettazione del business per %s.", what), link)}, nil
	}
	if err != nil {
		return nil, err
	}
	link = s.Link("/test/cycles/" + url.PathEscape(cycle.ID))
	status := cycle.AcceptanceStatus
	if status == "signed" {
		who := "Business"
		if cycle.DisplayName != nil {
			who = *cycle.DisplayName
		}
		return []GateReason{g.Reason(r, "pass", fmt.Sprintf("UAT di %s firmato da %s.", what, who), link)}, nil
	}
	counts, err := gq.AcceptanceCaseCounts(ctx, cycle.ID)
	if err != nil {
		return nil, err
	}
	why := acceptanceUnsignedReason(status, int(counts.Failed), int(counts.Blocked), int(counts.NotRun))
	return []GateReason{g.Reason(r, "fail", fmt.Sprintf("UAT di %s non firmato: %s.", what, why), link)}, nil
}

// acceptanceSubject descrive applicazione e versione nei messaggi del gate.
func acceptanceSubject(g *GateCtx) string {
	what := g.app.Code
	if what == "" {
		what = g.app.Key
	}
	if g.in.Version != "" {
		what += " " + g.in.Version
	}
	return what
}

// acceptanceNotRequired restituisce il motivo «pass» se la condizione della regola non è vera; nil se l'UAT serve.
func (s *Service) acceptanceNotRequired(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule, rawWhen string) ([]GateReason, error) {
	when := strings.TrimSpace(rawWhen)
	if when == "" {
		return nil, nil
	}
	cond, err := engine.ParseCondition(when)
	if err != nil {
		return nil, err
	}
	facts, err := s.sectestFacts(ctx, tx, g)
	if err != nil {
		return nil, err
	}
	if !cond.Eval(facts) {
		return []GateReason{g.Reason(r, "pass", fmt.Sprintf("L'UAT non è richiesto: la condizione «%s» non è vera.", when), "")}, nil
	}
	return nil, nil
}

// acceptanceCyclesLink costruisce il collegamento all'elenco dei cicli.
func (s *Service) acceptanceCyclesLink(g *GateCtx, p acceptanceParams, numbers []string) string {
	// La firma vale per la versione dichiarata. Un change comune non trasferisce
	// la firma a un'altra versione. Fra prove equivalenti conta il ciclo più recente.
	change := plan.NormChange(g.in.Change)
	if change == "" && len(numbers) > 0 {
		change = numbers[0]
	}
	q := url.Values{"status": {"all"}, "app": {g.AppID}, "version": {g.in.Version}, "kind": {p.kinds()[0]}}
	if change != "" {
		q.Set("change", change)
	}
	return s.Link("/test/cycles?" + q.Encode())
}

func acceptanceUnsignedReason(status string, failed, blocked, noRun int) string {
	switch {
	case failed+blocked+noRun > 0:
		var parts []string
		if blocked > 0 {
			parts = append(parts, countPhrase(blocked, "caso bloccato", "casi bloccati"))
		}
		if failed > 0 {
			parts = append(parts, countPhrase(failed, "caso fallito", "casi falliti"))
		}
		if noRun > 0 {
			parts = append(parts, countPhrase(noRun, "caso non eseguito", "casi non eseguiti"))
		}
		return "criteri non soddisfatti (" + strings.Join(parts, ", ") + ")"
	case status == "requested":
		return "la firma è stata chiesta e aspetta la decisione"
	case status == "rejected":
		return "la firma è stata respinta"
	default:
		return "la firma non è stata ancora chiesta"
	}
}

func plannedAcceptance(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule, link string, numbers []string) ([]GateReason, error) {
	plan, err := gatesql.New(tx).PlannedAcceptance(ctx, gatesql.PlannedAcceptanceParams{AppID: g.AppID, Version: g.in.Version, Numbers: numbers})
	if err != nil || !plan.PlanExists {
		return nil, err
	}
	status, key := "pass", "programs.clear"
	if !plan.PlanValid {
		status, key = "fail", "programs.gap"
	} else if plan.PlanResidual {
		key = "programs.residual"
	}
	return []GateReason{g.Reason(r, status, i18n.Tc(ctx, key), link)}, nil
}

func countPhrase(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
