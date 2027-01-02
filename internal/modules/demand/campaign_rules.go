package demand

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/campaignsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Le due regole facoltative di una campagna: le richieste si inviano solo durante la raccolta, e i budget vanno in
// approvazione solo dopo il confronto. Un'organizzazione che non le accende lavora come se non ci fossero.

func init() {
	i18n.Register(map[string]i18n.Msg{
		"demand.collection.name": {It: "Periodo della raccolta", En: "Collection period"},
		"demand.collection.early": {
			It: "per «{campaign}» le richieste si inviano dal {from}: fino ad allora questa resta in bozza (gli obblighi normativi fanno eccezione)",
			En: "for “{campaign}”, requests can be sent from {from}: until then this one stays a draft (regulatory obligations are exempt)"},
		"demand.collection.late": {
			It: "la raccolta delle richieste per «{campaign}» è finita il {to}: questa resta in bozza finché chi gestisce la campagna non prolunga le date (gli obblighi normativi fanno eccezione)",
			En: "the collection of requests for “{campaign}” ended on {to}: this one stays a draft until whoever manages the campaign extends the dates (regulatory obligations are exempt)"},
	})
}

// Rules sono le regole di una campagna.
type Rules struct {
	// HoldSubmissions: le richieste si inviano solo nelle date della fase di raccolta.
	HoldSubmissions bool `json:"hold_submissions"`
	// HoldBudgets: i budget dell'anno vanno in approvazione solo dopo la chiusura.
	HoldBudgets bool `json:"hold_budgets"`
	// FundID: le richieste competono per i soldi di questo fondo; vuoto = per tutto il budget dell'anno.
	FundID string `json:"fund_id"`
}

// RulesInput: le regole da cambiare; quelle assenti restano come sono.
type RulesInput struct {
	HoldSubmissions *bool   `json:"hold_submissions"`
	HoldBudgets     *bool   `json:"hold_budgets"`
	FundID          *string `json:"fund_id"`
}

// saveRules applica le regole indicate e dice se qualcosa è cambiato. phases sono le fasi come restano dopo la modifica:
// senza le date della raccolta la prima regola non saprebbe quando aprire e chiudere.
func saveRules(ctx context.Context, tx pgx.Tx, x *Campaign, in RulesInput, phases []Phase) (*Rules, error) {
	next := x.Rules
	if in.HoldSubmissions != nil {
		next.HoldSubmissions = *in.HoldSubmissions
	}
	if in.HoldBudgets != nil {
		next.HoldBudgets = *in.HoldBudgets
	}
	if in.FundID != nil && *in.FundID != next.FundID {
		if next.FundID = *in.FundID; next.FundID != "" {
			if ok, err := campaignsql.New(tx).FundExists(ctx, next.FundID); err != nil {
				return nil, err
			} else if !ok {
				return nil, engine.InvalidCode("validation.not_found", "fund_id", "il fondo non esiste")
			}
		}
	}
	if next.HoldSubmissions && !collectDated(phases) {
		return nil, engine.InvalidCode("validation.campagna.collect_dates", "hold_submissions", "per limitare gli invii servono le date della raccolta")
	}
	if next == x.Rules {
		return nil, nil
	}
	return &next, campaignsql.New(tx).SetRules(ctx, campaignsql.SetRulesParams{ID: x.ID, HoldSubmissions: next.HoldSubmissions, HoldBudgets: next.HoldBudgets, FundID: sqlval.OptionalString(next.FundID)})
}

func collectDated(phases []Phase) bool {
	for _, p := range phases {
		if p.Key == PhaseCollect {
			return p.StartsOn != nil || p.EndsOn != nil
		}
	}
	return false
}

// Collection è la raccolta che oggi tiene ferme le richieste: non è ancora cominciata (From) o è già finita (To).
type Collection struct {
	Campaign string
	From, To *time.Time
}

// closedCollection dice quale raccolta ferma gli invii nel giorno indicato, nil se si può inviare. Basta una campagna
// aperta che accetti richieste: una nuova entra in quella. Fra quelle ferme si dice la prossima ad aprire, altrimenti
// l'ultima finita.
func closedCollection(open []campaignsql.OpenCollectionsRow, today time.Time) *Collection {
	var next, last *Collection
	for _, c := range open {
		early := c.StartsOn != nil && c.StartsOn.After(today)
		late := c.EndsOn != nil && c.EndsOn.Before(today)
		if !c.HoldSubmissions || (!early && !late) {
			return nil
		}
		if early && next == nil { // sono in ordine di inizio
			next = &Collection{Campaign: c.Title, From: c.StartsOn}
		}
		if late && (last == nil || c.EndsOn.After(*last.To)) {
			last = &Collection{Campaign: c.Title, To: c.EndsOn}
		}
	}
	if next != nil {
		return next
	}
	return last
}

// collectionNotice blocca l'invio di una richiesta fuori dal periodo di raccolta. Vale per l'uscita dalla prima fase del
// percorso, comunque si chiami; annullare una bozza si può sempre.
func (s *Service) collectionNotice(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
	if el.TypeKey != TypeKey || step.To.Category == "cancelled" {
		return nil, nil
	}
	q := campaignsql.New(tx)
	open, err := q.OpenCollections(ctx)
	if err != nil {
		return nil, err
	}
	closed := closedCollection(open, time.Now().UTC().Truncate(24*time.Hour))
	if closed == nil {
		return nil, nil
	}
	phases, _, err := s.eng.Phases(ctx, tx, el)
	if err != nil || len(phases) == 0 || phases[0].Name != step.From.Name {
		return nil, err
	}
	if free, err := q.SubmissionExempt(ctx, campaignsql.SubmissionExemptParams{ElementID: el.ID, FromState: step.From.Name}); err != nil || free {
		return nil, err
	}
	w := engine.TransitionWarning{Key: "collection_period", Name: i18n.Tc(ctx, "demand.collection.name"), Block: true}
	if closed.From != nil {
		w.Message = i18n.Tc(ctx, "demand.collection.early", i18n.P{"campaign": closed.Campaign, "from": closed.From.Format("02/01/2006")})
	} else {
		w.Message = i18n.Tc(ctx, "demand.collection.late", i18n.P{"campaign": closed.Campaign, "to": closed.To.Format("02/01/2006")})
	}
	return []engine.TransitionWarning{w}, nil
}

// Holding è la campagna che tiene ferma l'approvazione dei budget di un esercizio.
type Holding struct {
	ID, Title string
	// FundID: aspettano solo i budget pagati da questo fondo; vuoto = tutti.
	FundID string
	// OthersCents: quanto chiedono le altre richieste in gara.
	OthersCents int64
	// InApproval: la campagna è chiusa e si decide per tutte le sue richieste insieme.
	InApproval bool
}

// HoldingBudget è la campagna che tiene ferma l'approvazione del budget di una richiesta per quell'esercizio; nil se nessuna
// lo fa.
func HoldingBudget(ctx context.Context, tx pgx.Tx, elementID, fiscalYearID string) (*Holding, error) {
	row, err := campaignsql.New(tx).CampaignHoldingBudget(ctx, campaignsql.CampaignHoldingBudgetParams{FiscalYearID: fiscalYearID, ElementID: elementID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := &Holding{ID: row.ID, Title: row.Title, FundID: sqlval.Deref(row.FundID), InApproval: row.InApproval}
	if row.InApproval {
		return out, nil
	}
	reqs, err := requestsOf(ctx, tx, &Campaign{ID: row.ID, FiscalYearID: fiscalYearID, Rules: Rules{FundID: out.FundID}})
	for _, r := range reqs {
		if r.ID != elementID && r.PaidBy == "" {
			out.OthersCents += r.AskedCents
		}
	}
	return out, err
}
