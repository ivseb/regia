package portfolio

// Gli esiti di una richiesta nella campagna che decide per la graduatoria.
const (
	RaceInside = "inside"  // ottiene un importo e ci sta
	RaceOver   = "over"    // ottiene un importo, ma i soldi finiscono prima
	RaceNotNow = "not_now" // non ottiene niente adesso
	RacePaid   = "paid"    // non è in gara: la paga qualcun altro
)

// Campaign è la campagna aperta o chiusa che decide chi entra. Quando c'è, la graduatoria riporta il suo esito e non una linea
// di taglio propria: due conti diversi sugli stessi soldi si smentirebbero.
type Campaign struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	FiscalYear string `json:"fiscal_year"`
	Status     string `json:"status"`
	Fund       string `json:"fund"`
	// EnvelopeCents è quanto c'è da dividere, RemainingCents quanto resta; nil se l'esercizio non ha un budget.
	EnvelopeCents  *int64 `json:"envelope_cents"`
	RemainingCents *int64 `json:"remaining_cents"`
	InsideCents    int64  `json:"inside_cents"`
	InsideCount    int    `json:"inside_count"`
	OverCount      int    `json:"over_count"`
	NotNowCount    int    `json:"not_now_count"`
	// Waits e Approved: si approva tutta insieme, e quella decisione manca ancora o c'è già.
	Waits    bool `json:"waits,omitempty"`
	Approved bool `json:"approved,omitempty"`
}

// Race è l'esito di una richiesta nella campagna. Inside e NotNow li dice la campagna, Outcome lo ricava FollowCampaign.
type Race struct {
	Inside      bool   `json:"-"`
	NotNow      bool   `json:"-"`
	Outcome     string `json:"outcome"`
	AskedCents  int64  `json:"asked_cents"`
	AmountCents int64  `json:"amount_cents"`
	LaterCents  int64  `json:"later_cents"`
	PaidBy      string `json:"paid_by,omitempty"`
	Note        string `json:"note,omitempty"`
}

// FollowCampaign mette nella graduatoria l'esito della campagna al posto della linea di taglio. Chi non è in gara resta senza
// esito: non è né dentro né fuori.
func (r *Ranking) FollowCampaign(c *Campaign, races map[string]*Race) {
	r.Campaign, r.Cut, r.FundedCount, r.FundedCents = c, nil, 0, 0
	for _, it := range r.Items {
		it.Race, it.Funded = races[it.ID], nil
		if it.Race == nil {
			continue
		}
		it.Race.settle()
		if it.Race.Outcome == RacePaid {
			continue
		}
		inside := it.Race.Inside
		it.Funded = &inside
		if inside {
			r.FundedCount++
			r.FundedCents += it.Race.AmountCents
		}
	}
}

// settle ricava l'esito. Oltre il budget la nota si toglie: direbbe che cosa si rinunciava per farla entrare, non perché è
// rimasta fuori.
func (r *Race) settle() {
	switch {
	case r.PaidBy != "":
		r.Outcome, r.Note = RacePaid, ""
	case r.NotNow:
		r.Outcome = RaceNotNow
	case r.Inside:
		r.Outcome = RaceInside
	default:
		r.Outcome, r.Note = RaceOver, ""
	}
}
