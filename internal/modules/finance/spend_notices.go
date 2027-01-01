package finance

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/modules/finance/internal/budgetsql"
)

// spendRoles: chi viene avvisato di quanto si è speso, tra i ruoli sul lavoro.
var spendRoles = []string{"project_manager", "sponsor", "business_owner"}

// moneyPeople dà, senza ripetizioni, chi ha uno dei ruoli su un progetto o sulle sue richieste.
func (s *Service) moneyPeople(ctx context.Context, tx pgx.Tx, ids, roles []string) ([]string, error) {
	seen := map[string]bool{}
	var who []string
	for _, id := range ids {
		holders, _, err := engine.RoleHolders(ctx, tx, id, roles)
		if err != nil {
			return nil, err
		}
		for _, h := range holders {
			if !seen[h] {
				seen[h] = true
				who = append(who, h)
			}
		}
	}
	return who, nil
}

func elementName(ctx context.Context, tx pgx.Tx, id string) (key, title string, err error) {
	head, err := allocsql.New(tx).OverrunTitle(ctx, id)
	return head.Ref, head.Title, err
}

// tellOverrun avvisa dello sforamento una volta sola per persona e per importo approvato: una revisione del budget riapre
// l'avviso. Lo riceve anche chi gestisce i budget, che è chi può trovare altri soldi.
func (s *Service) tellOverrun(ctx context.Context, tx pgx.Tx, actor engine.Actor, who []string, o *Overrun) error {
	fin, err := budgetsql.New(tx).MembersWithPermission(ctx, "finance.write")
	if err != nil {
		return err
	}
	seen := map[string]bool{actor.MemberID: true}
	for _, id := range who {
		seen[id] = true
	}
	for _, id := range fin {
		if !seen[id] {
			who = append(who, id)
		}
	}
	if len(who) == 0 {
		return nil
	}
	fresh, err := allocsql.New(tx).OverrunFreshRecipients(ctx, allocsql.OverrunFreshRecipientsParams{Members: who, Kind: notify.KindBudget,
		ElementID: o.ElementID, ApprovedCents: strconv.FormatInt(o.ApprovedCents, 10)})
	if err != nil {
		return err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindBudget, fresh, overrunNotice{Event: "budget_overrun", ElementID: o.ElementID,
		Key: o.ElementKey, Title: o.ElementTitle, ApprovedCents: o.ApprovedCents, ExposureCents: o.ExposureCents, OverCents: o.OverCents})
	return err
}

// spending è quanto un lavoro ha speso e ordinato, rispetto a ciò che gli è stato approvato.
type spending struct {
	element, key, title string
	approved, exposure  int64
}

// thresholdNotice è il contenuto dell'avviso «siete all'80% del budget».
type thresholdNotice struct {
	Event         string `json:"event"`
	ElementID     string `json:"element_id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	Percent       int    `json:"percent"`
	ApprovedCents int64  `json:"approved_cents"`
	ExposureCents int64  `json:"exposure_cents"`
}

// crossed è la percentuale più alta raggiunta tra quelle scelte; zero se nessuna.
func (p spending) crossed(thresholds []int) int {
	top := 0
	for _, t := range thresholds {
		if t > top && p.exposure*100 >= int64(t)*p.approved {
			top = t
		}
	}
	return top
}

// over100 tiene le percentuali oltre il budget: fino a 100 lo sforamento dice già tutto.
func over100(thresholds []int) []int {
	var out []int
	for _, t := range thresholds {
		if t > 100 {
			out = append(out, t)
		}
	}
	return out
}

// noteThreshold avvisa quando si raggiunge una percentuale del budget, una volta sola per percentuale e per importo approvato.
// Se una voce ne supera due insieme si dice solo la più alta.
func (p spending) noteThreshold(ctx context.Context, tx pgx.Tx, who []string, thresholds []int) error {
	top := p.crossed(thresholds)
	if top == 0 || len(who) == 0 {
		return nil
	}
	fresh, err := allocsql.New(tx).ThresholdFreshRecipients(ctx, allocsql.ThresholdFreshRecipientsParams{Members: who, Kind: notify.KindBudget,
		Event: notify.BudgetThresholdEvent, ElementID: p.element, ApprovedCents: strconv.FormatInt(p.approved, 10), Percent: int32(top)}) //nolint:gosec // percentuali tra 1 e 200
	if err != nil {
		return err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindBudget, fresh, thresholdNotice{Event: notify.BudgetThresholdEvent, ElementID: p.element,
		Key: p.key, Title: p.title, Percent: top, ApprovedCents: p.approved, ExposureCents: p.exposure})
	return err
}
