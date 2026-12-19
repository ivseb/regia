package devsecops

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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

func (s *Service) ruleAcceptance(ctx context.Context, tx pgx.Tx, g *gateCtx, r GateRule) ([]GateReason, error) {
	var p acceptanceParams
	if err := strictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	what := g.app.Code
	if what == "" {
		what = g.app.Key
	}
	if g.in.Version != "" {
		what += " " + g.in.Version
	}
	if when := strings.TrimSpace(p.When); when != "" {
		cond, err := engine.ParseCondition(when)
		if err != nil {
			return nil, err
		}
		facts, err := s.sectestFacts(ctx, tx, g)
		if err != nil {
			return nil, err
		}
		if !cond.Eval(facts) {
			return []GateReason{g.reason(r, "pass", fmt.Sprintf("L'UAT non è richiesto: la condizione «%s» non è vera.", when), "")}, nil
		}
	}
	// Un'altra modifica appartenente alla stessa richiesta non è un alias.
	scope := *g
	if normChange(g.in.Change) != "" {
		scope.reqID = ""
	}
	numbers, err := changeNumbers(ctx, tx, &scope)
	if err != nil {
		return nil, err
	}
	if numbers == nil {
		numbers = []string{}
	}
	// La firma vale per la versione dichiarata. Un change comune non trasferisce
	// la firma a un'altra versione. Fra prove equivalenti conta il ciclo più recente.
	change := normChange(g.in.Change)
	if change == "" && len(numbers) > 0 {
		change = numbers[0]
	}
	q := url.Values{"status": {"all"}, "app": {g.appID}, "version": {g.in.Version}, "kind": {p.kinds()[0]}}
	if change != "" {
		q.Set("change", change)
	}
	link := s.link("/test/cycles?" + q.Encode())
	if strings.TrimSpace(g.in.Version) == "" {
		return []GateReason{g.reason(r, "fail", "Indica la versione per verificare la firma UAT di "+what+".", link)}, nil
	}
	if planned, err := plannedAcceptance(ctx, tx, g, r, link, numbers); err != nil || planned != nil {
		return planned, err
	}
	var id, name, status string
	var signedBy *string
	var signedAt *time.Time
	err = tx.QueryRow(ctx, `select s.id::text, s.name, s.acceptance_status, m.display_name, s.acceptance_signed_at
		from test_sets s left join members m on m.tenant_id = s.tenant_id and m.id = s.acceptance_signed_by
		where s.origin = 'native' and s.cycle_kind = any($1) and s.application_element_id::text = $2
		  and lower(s.release) = lower($3)
          and (cardinality($4::text[]) = 0 or s.change_number = '' or s.change_number = any($4))
        order by (s.change_number = any($4)) desc, s.first_seen_at desc, s.id desc limit 1`, p.kinds(), g.appID, g.in.Version, numbers).
		Scan(&id, &name, &status, &signedBy, &signedAt)
	if err == pgx.ErrNoRows {
		return []GateReason{g.reason(r, "fail", fmt.Sprintf("Manca l'accettazione del business per %s.", what), link)}, nil
	}
	if err != nil {
		return nil, err
	}
	link = s.link("/test/cycles/" + url.PathEscape(id))
	if status == "signed" {
		who := "Business"
		if signedBy != nil {
			who = *signedBy
		}
		return []GateReason{g.reason(r, "pass", fmt.Sprintf("UAT di %s firmato da %s.", what, who), link)}, nil
	}
	var failed, blocked, noRun int
	if err := tx.QueryRow(ctx, `select count(*) filter (where status = 'failed'), count(*) filter (where status = 'blocked'),
			count(*) filter (where status in ('no_run', 'not_completed')) from test_set_items where test_set_id::text = $1`, id).Scan(&failed, &blocked, &noRun); err != nil {
		return nil, err
	}
	var why string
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
		why = "criteri non soddisfatti (" + strings.Join(parts, ", ") + ")"
	case status == "requested":
		why = "la firma è stata chiesta e aspetta la decisione"
	case status == "rejected":
		why = "la firma è stata respinta"
	default:
		why = "la firma non è stata ancora chiesta"
	}
	return []GateReason{g.reason(r, "fail", fmt.Sprintf("UAT di %s non firmato: %s.", what, why), link)}, nil
}

func plannedAcceptance(ctx context.Context, tx pgx.Tx, g *gateCtx, r GateRule, link string, numbers []string) ([]GateReason, error) {
	var exists, valid, residual bool
	err := tx.QueryRow(ctx, `with plans as (select p.anchor_id,s.change_number from acceptance_plans p join test_sets s on s.id=p.anchor_id
 where s.application_element_id::text=$1 and lower(s.release)=lower($2)),
 matched as (select * from plans where (cardinality($3::text[])=0 or change_number='' or change_number=any($3)))
 select exists(select from plans),exists(select from matched) and not exists(select from matched m where acceptance_uncovered(m.anchor_id)
 or exists(select from acceptance_gaps(m.anchor_id))),exists(select from matched m join acceptance_targets t on t.anchor_id=m.anchor_id
 join acceptance_conditions c on c.cycle_id=t.cycle_id where t.mandatory and c.closed_at is null)`, g.appID, g.in.Version, numbers).Scan(&exists, &valid, &residual)
	if err != nil || !exists {
		return nil, err
	}
	status, key := "pass", "programs.clear"
	if !valid {
		status, key = "fail", "programs.gap"
	} else if residual {
		key = "programs.residual"
	}
	return []GateReason{g.reason(r, status, i18n.Tc(ctx, key), link)}, nil
}

func countPhrase(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
