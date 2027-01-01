package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify/internal/notifysql"
	"regia/internal/platform/i18n"
)

// KindBudget: budget gerarchico: avviso ai responsabili prima della
// chiusura di un periodo («Ti restano 40.000 € non impegnati nel semestre»). Sta in un file
// a parte per aggiungersi a Kinds senza toccare la lista degli altri moduli. Non è legato a
// un elemento: la notifica ha element_id nullo.
const KindBudget = "budget"

// AreaAssignedEvent è l'avviso a chi guida un'area: ha ricevuto un budget, o il suo importo è cambiato.
const AreaAssignedEvent = "area_assigned"

// BudgetLostEvent: il lavoro è ripartito, ma una parte dei soldi che aveva lasciato non c'è più.
const BudgetLostEvent = "budget_lost"

// BudgetThresholdEvent: speso e ordinato hanno raggiunto una delle percentuali scelte dall'organizzazione.
const BudgetThresholdEvent = "budget_threshold"

// BeyondUnlockedEvent: un progetto ha speso più di quanto è stato sbloccato.
const BeyondUnlockedEvent = "beyond_unlocked"

func init() { Kinds = append(Kinds, KindBudget) }

// Amount scrive centesimi come negli avvisi sui soldi, nella lingua indicata.
func Amount(lang string, cents int64) string {
	if lang == i18n.En {
		return euroEn(cents)
	}
	return euro(cents)
}

func describeBudget(lang string, it Item) string {
	str := func(k string) string { s, _ := it.Payload[k].(string); return s }
	en := lang == i18n.En
	switch str("event") {
	case "budget_requested":
		// «Chiedi il budget alla finanza» (internal/api/todo/todo_budget.go).
		who, key := it.ActorName, it.ElementKey
		if en {
			if who == "" {
				who = "Someone"
			}
			return fmt.Sprintf("%s asks for the budget of %s: write it in the request", who, key)
		}
		if who == "" {
			who = "Qualcuno"
		}
		return fmt.Sprintf("%s chiede il budget di %s: scrivilo nella richiesta", who, key)
	case "budget_reduced":
		// Approvato per un importo più basso di quello presentato (finance.applyApprovedTarget).
		pr, _ := it.Payload["presented_cents"].(float64)
		ap, _ := it.Payload["approved_cents"].(float64)
		if en {
			return withNote(fmt.Sprintf("Budget of %s approved for %s instead of the %s submitted", it.ElementKey, euroEn(int64(ap)), euroEn(int64(pr))), str("note"))
		}
		return withNote(fmt.Sprintf("Budget di %s approvato per %s invece dei %s presentati", it.ElementKey, euro(int64(ap)), euro(int64(pr))), str("note"))
	case BudgetRejectedEvent, BudgetDeferredEvent, BudgetFreedEvent, MoneyAskedEvent, MoneyGrantedEvent, MoneyRefusedEvent, DaysGrantedEvent, CloseProposedEvent:
		return describeMoneyAsk(lang, it)
	case BudgetLostEvent:
		amt, _ := it.Payload["amount_cents"].(float64)
		if en {
			return fmt.Sprintf("%s has restarted, but %s of its budget is no longer available: it has to be asked for again", it.ElementKey, Amount(lang, int64(amt)))
		}
		return fmt.Sprintf("%s è ripartito, ma %s del suo budget non sono più disponibili: vanno chiesti di nuovo", it.ElementKey, Amount(lang, int64(amt)))
	case "budget_overrun", BudgetThresholdEvent:
		ap, _ := it.Payload["approved_cents"].(float64)
		ex, _ := it.Payload["exposure_cents"].(float64)
		pct, _ := it.Payload["percent"].(float64)
		return describeSpending(en, str("key"), int64(ex), int64(ap), int(pct))
	case BeyondUnlockedEvent:
		return describeBeyondUnlocked(lang, it)
	case "transfer_done":
		// Trasferimento tra aree valso subito, senza approvazione (finance.CreateAllocTransfer).
		amt, _ := it.Payload["amount_cents"].(float64)
		if en {
			return fmt.Sprintf("Finance moved %s from “%s” to “%s”", euroEn(int64(amt)), str("from"), str("to"))
		}
		return fmt.Sprintf("La finanza ha spostato %s da «%s» a «%s»", euro(int64(amt)), str("from"), str("to"))
	case AreaAssignedEvent:
		// Budget assegnato a chi guida un'area, o cambiato (finance.SaveAreas).
		amt, _ := it.Payload["amount_cents"].(float64)
		if en {
			return fmt.Sprintf("Budget %s of “%s”: %s", str("period"), str("node"), euroEn(int64(amt)))
		}
		return fmt.Sprintf("Budget %s di «%s»: %s", str("period"), str("node"), euro(int64(amt)))
	case PromiseConfirmedEvent, PromiseRemovedEvent, PromiseRestoredEvent, InstallmentReleasedEvent:
		// Soldi di un anno dopo confermati o tolti, o una rata sbloccata (pacchetto finance/funds).
		amt, _ := it.Payload["amount_cents"].(float64)
		return describeMoneyYear(en, str("event"), it.ElementKey, str("year"), int64(amt), str("note"))
	case "period_closing":
		days, _ := it.Payload["days"].(float64)
		cents, _ := it.Payload["residual_cents"].(float64)
		return describeClosing(en, int(days), int64(cents), str("period"), str("node"))
	}
	return "Budget"
}

// describeClosing ricorda a chi guida un'area quanto le resta prima che il periodo si chiuda.
func describeClosing(en bool, days int, cents int64, period, node string) string {
	if en {
		when := fmt.Sprintf("in %d days", days)
		switch days {
		case 0:
			when = "today"
		case 1:
			when = "tomorrow"
		}
		return fmt.Sprintf("You have %s not committed in “%s” (%s): the period closes %s",
			euroEn(cents), period, node, when)
	}
	when := fmt.Sprintf("tra %d giorni", days)
	switch days {
	case 0:
		when = "oggi"
	case 1:
		when = "domani"
	}
	return fmt.Sprintf("Ti restano %s non impegnati in «%s» (%s): il periodo si chiude %s",
		euro(cents), period, node, when)
}

// describeSpending dice quanto si è speso e ordinato rispetto al budget approvato: oltre, oppure arrivati a una delle
// percentuali scelte dall'organizzazione.
func describeSpending(en bool, key string, exposure, approved int64, percent int) string {
	switch {
	case percent > 0 && en:
		return fmt.Sprintf("%s has reached %d%% of its budget: %s spent and ordered against %s approved", key, percent, euroEn(exposure), euroEn(approved))
	case percent > 0:
		return fmt.Sprintf("%s è arrivato al %d%% del budget: %s tra speso e ordinato su %s approvati", key, percent, euro(exposure), euro(approved))
	case en:
		return fmt.Sprintf("Budget exceeded on %s: %s spent and committed against %s approved", key, euroEn(exposure), euroEn(approved))
	}
	return fmt.Sprintf("Budget superato su %s: speso e impegnato %s su %s approvati", key, euro(exposure), euro(approved))
}

func describeBeyondUnlocked(lang string, it Item) string {
	key, _ := it.Payload["key"].(string)
	un, _ := it.Payload["unlocked_cents"].(float64)
	sp, _ := it.Payload["spent_cents"].(float64)
	if lang == i18n.En {
		return fmt.Sprintf("%s has spent more than was released: %s of %s", key, Amount(lang, int64(sp)), Amount(lang, int64(un)))
	}
	return fmt.Sprintf("%s ha speso più di quanto è stato sbloccato: %s su %s", key, Amount(lang, int64(sp)), Amount(lang, int64(un)))
}

// euroEn formatta centesimi all'inglese: «€40,000» (con i decimali solo se servono).
func euroEn(c int64) string {
	it := euro(c) // «-40.000,50 €»
	it = strings.TrimSuffix(it, " €")
	neg := strings.HasPrefix(it, "-")
	it = strings.TrimPrefix(it, "-")
	it = strings.NewReplacer(".", ",", ",", ".").Replace(it)
	if neg {
		return "-€" + it
	}
	return "€" + it
}

// euro formatta centesimi come «40.000 €» (con i decimali solo se servono).
func euro(c int64) string {
	neg := c < 0
	if neg {
		c = -c
	}
	units := fmt.Sprint(c / 100)
	var b strings.Builder
	for i, r := range units {
		if i > 0 && (len(units)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if c%100 != 0 {
		out += fmt.Sprintf(",%02d", c%100)
	}
	if neg {
		out = "-" + out
	}
	return out + " €"
}

// EmitDirect scrive una notifica senza elemento per ogni membro attivo indicato (rispettando le
// preferenze di silenziamento) e, se le email sono attive, l'evento nell'outbox. Restituisce i
// destinatari.
func EmitDirect(ctx context.Context, tx pgx.Tx, kind string, members []string, payload map[string]any) ([]string, error) {
	if payload == nil {
		return EmitDirectPayload(ctx, tx, kind, members, struct{}{})
	}
	return EmitDirectPayload(ctx, tx, kind, members, payload)
}

// EmitDirectPayload consegna i dati tipizzati al driver JSON di PostgreSQL.
// Mantiene gli stessi controlli sui destinatari di EmitDirect.
func EmitDirectPayload(ctx context.Context, tx pgx.Tx, kind string, members []string, payload any) ([]string, error) {
	if !ValidKind(kind) || len(members) == 0 {
		return nil, nil
	}
	if payload == nil {
		payload = struct{}{}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return notifysql.New(tx).EmitDirect(ctx, notifysql.EmitDirectParams{Members: members, Kind: kind, Payload: body, EmailEnabled: EmailEnabled()})
}

// Gli avvisi sui soldi di un lavoro negli anni dopo e sulle sue rate.
const (
	PromiseConfirmedEvent    = "promise_confirmed"
	PromiseRemovedEvent      = "promise_removed"
	PromiseRestoredEvent     = "promise_restored"
	InstallmentReleasedEvent = "installment_released"
)

func describeMoneyYear(en bool, event, key, year string, cents int64, note string) string {
	var text string
	switch {
	case event == PromiseConfirmedEvent && en:
		text = fmt.Sprintf("%s for %s confirmed on %s", euroEn(cents), year, key)
	case event == PromiseConfirmedEvent:
		text = fmt.Sprintf("Confermati %s per il %s a %s", euro(cents), year, key)
	case event == PromiseRemovedEvent && en:
		text = fmt.Sprintf("The %s promised to %s for %s have been withdrawn", euroEn(cents), key, year)
	case event == PromiseRemovedEvent:
		text = fmt.Sprintf("Tolti i %s promessi a %s per il %s", euro(cents), key, year)
	case event == PromiseRestoredEvent && en:
		text = fmt.Sprintf("The %s promised to %s for %s are back: they still have to be confirmed", euroEn(cents), key, year)
	case event == PromiseRestoredEvent:
		text = fmt.Sprintf("Rimessi i %s promessi a %s per il %s: restano da confermare", euro(cents), key, year)
	case en:
		text = fmt.Sprintf("%s can now use another %s of its %s budget", key, euroEn(cents), year)
	default:
		text = fmt.Sprintf("%s può usare altri %s del budget %s", key, euro(cents), year)
	}
	return withNote(text, note)
}

// withNote aggiunge a un avviso le parole di chi ha deciso.
func withNote(text, note string) string {
	if note == "" {
		return text
	}
	return text + ": " + note
}
