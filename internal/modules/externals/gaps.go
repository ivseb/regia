package externals

import (
	"slices"
	"time"
)

// Che cosa può mancare a un servizio.
const (
	GapBack     = "back"     // detto tolto, ma un controllo lo trova ancora
	GapOwner    = "owner"    // nessuno ne risponde
	GapData     = "data"     // non si sa che dati vede
	GapDeal     = "deal"     // vede dati di persone senza un accordo
	GapRegion   = "region"   // vede dati di persone e non si sa dove li tiene
	GapOutside  = "outside"  // dati di persone fuori dall'Unione europea
	GapExpired  = "expired"  // accordo scaduto
	GapExpiring = "expiring" // accordo che scade presto
	GapUnused   = "unused"   // nessuno risulta usarlo
)

// expiringDays: un contratto si ridiscute con questo anticipo.
const expiringDays = 60

// assess dice che cosa manca e a che punto è il servizio. inUse: qualcuno lo usa, anche se chi guarda non può sapere chi.
func (x *Item) assess(status string, recorded, inUse bool, accepted []string, now time.Time) {
	x.Gaps = []Gap{}
	back := x.StillFound && x.Status != nil && x.LastFound != nil && x.LastFound.After(*x.Status.At)
	switch {
	case status == "ours":
		x.State = StateOurs
		return
	case status == "retired" && back:
		x.State, x.Gaps = StateFix, []Gap{{Code: GapBack}}
		return
	case status == "retired":
		x.State = StateRetired
		return
	case !recorded:
		x.State = StateNew
		return
	}
	x.State = StateOK
	for _, code := range x.missing(inUse, now) {
		ok := slices.Contains(accepted, code)
		x.Gaps = append(x.Gaps, Gap{Code: code, Accepted: ok})
		if !ok {
			x.State = StateFix
		}
	}
}

func (x *Item) missing(inUse bool, now time.Time) []string {
	var out []string
	add := func(code string, when bool) {
		if when {
			out = append(out, code)
		}
	}
	people := x.DataLevel == "personal" || x.DataLevel == "sensitive"
	add(GapOwner, x.OwnerID == "")
	add(GapData, x.DataLevel == "")
	add(GapDeal, people && x.Agreement.Kind != "contract" && x.Agreement.Kind != "terms")
	add(GapRegion, people && x.Region == "")
	add(GapOutside, people && x.Region == "outside")
	if until, err := time.Parse(time.DateOnly, x.Agreement.Until); err == nil {
		today := now.UTC().Truncate(24 * time.Hour)
		add(GapExpired, until.Before(today))
		add(GapExpiring, !until.Before(today) && until.Before(today.AddDate(0, 0, expiringDays+1)))
	}
	add(GapUnused, !inUse && x.People == "")
	return out
}

// open sono le cose che mancano davvero, senza quelle che vanno bene così.
func (x *Item) open() []string {
	var out []string
	for _, g := range x.Gaps {
		if !g.Accepted {
			out = append(out, g.Code)
		}
	}
	return out
}
