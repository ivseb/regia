package charts

import "time"

// maxAhead è quanti mesi avanti si mostrano: una data più lontana sta nel gruppo LaterMonths.
const maxAhead = 36

// Esiti di un rilascio, nell'ordine in cui si mostrano.
const (
	OutcomeGood     = "good"
	OutcomeFailed   = "failed"
	OutcomeReverted = "reverted"
	OutcomeIncident = "incident"
	OutcomeHotfix   = "hotfix"
)

var (
	outcomeOrder = []string{OutcomeGood, OutcomeIncident, OutcomeReverted, OutcomeHotfix, OutcomeFailed}
	signalOrder  = []string{"red", "amber", "green", "none"}
)

// Project è un progetto aperto che la persona può leggere.
type Project struct {
	ID, Ref, Title string
	// Signal: red, amber, green, none (senza piano).
	Signal  string
	Manager Option
	Program Option
	// End è la fine prevista (AAAA-MM-GG), vuota se non c'è.
	End string
	// Late sono i giorni lavorativi oltre la fine approvata: nil senza un piano approvato, negativi in anticipo.
	Late *int
	// ShowsBudget: chi guarda vede il budget di questo progetto. Approved è zero se non è stato approvato.
	ShowsBudget     bool
	Approved, Spent int64
}

// Projects calcola un grafico sui progetti aperti. Per il ritardo contano quelli con un piano approvato, per il
// budget quelli con un budget approvato che la persona vede.
func Projects(rows []Project, spec Spec, today time.Time) (*Data, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	first := MonthStart(today)
	last := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, maxAhead, 0).Format(monthFormat)
	entries := []Entry{}
	budget := false
	for _, p := range rows {
		budget = budget || p.ShowsBudget
		e := Entry{Item: Item{ID: p.ID, Ref: p.Ref, Title: p.Title, Note: p.Program.Label, Day: p.End}, Filter: p.Program, Num: 1}
		if spec.By == ByProgram {
			e.Note = p.Manager.Label
		}
		switch spec.Measure {
		case MeasureLate:
			if p.Late == nil {
				continue
			}
			e.Num = float64(max(*p.Late, 0))
			e.Value, e.Rank = e.Num, e.Num
		case MeasureSpent:
			if !p.ShowsBudget || p.Approved <= 0 {
				continue
			}
			e.Num, e.Den = float64(p.Spent), float64(p.Approved)
			e.Value = Percent(e.Num, e.Den)
			e.Rank = e.Value
		default:
			// Prima quelli che finiscono prima; in coda quelli senza una data.
			if d, err := time.Parse(time.DateOnly, p.End); err == nil {
				e.Rank = -float64(d.Unix())
			} else {
				e.Rank = -float64(1 << 62)
			}
		}
		e.Key, e.Label = p.group(spec.By, first, last)
		entries = append(entries, e)
	}
	l := layout{floor: first}
	if spec.By == BySignal {
		l.order = signalOrder
	}
	d := collect(entries, spec, l)
	if !budget && len(rows) > 0 {
		d.Locked = []string{MeasureSpent}
	}
	return d, nil
}

// group dice in quale gruppo cade il progetto.
func (p Project) group(by, first, last string) (key, label string) {
	switch by {
	case BySignal:
		return p.Signal, ""
	case ByProject:
		return p.ID, p.Title
	case ByProgram:
		return p.Program.Key, p.Program.Label
	case ByManager:
		return p.Manager.Key, p.Manager.Label
	}
	if len(p.End) < len(monthFormat) {
		return "", ""
	}
	month := p.End[:len(monthFormat)]
	switch {
	case month < first:
		return EarlierMonths, ""
	case month > last:
		return LaterMonths, ""
	}
	return month, ""
}

// Release è un rilascio in produzione concluso, bene o male.
type Release struct {
	ID, Title string
	// Page è l'id della sua scheda, vuoto se non ne ha una.
	Page      string
	App, Team Option
	Outcome   string
	At        time.Time
}

// Releases calcola un grafico sui rilasci in produzione del periodo; i mesi sono quelli del fuso loc.
func Releases(rows []Release, spec Spec, today time.Time, loc *time.Location) (*Data, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(rows))
	for _, r := range rows {
		at := r.At.In(loc)
		bad := r.Outcome != OutcomeGood
		e := Entry{Item: Item{ID: r.ID, Title: r.Title, Page: r.Page, Note: r.Outcome, Day: at.Format(time.DateOnly)}, Filter: r.App, Num: 1, Rank: float64(at.Unix())}
		if spec.Measure == MeasureFailed {
			e.Num, e.Den = 0, 1
			if bad {
				// In testa quelli andati male: sono loro a fare la percentuale.
				e.Num = 1
				e.Rank += 1 << 40
			}
		}
		switch spec.By {
		case ByApplication:
			e.Key, e.Label = r.App.Key, r.App.Label
		case ByTeam:
			e.Key, e.Label = r.Team.Key, r.Team.Label
		case ByOutcome:
			e.Key, e.Note = r.Outcome, r.Team.Label
		default:
			e.Key = at.Format(monthFormat)
		}
		entries = append(entries, e)
	}
	l := layout{first: spec.PeriodStart(today).Format(monthFormat), last: today.Format(monthFormat)}
	if spec.By == ByOutcome {
		l.order = outcomeOrder
	}
	return collect(entries, spec, l), nil
}

// Hours sono i minuti registrati su un'attività dentro un gruppo (una persona, un mese…).
type Hours struct {
	ID, Ref, Title string
	Key, Label     string
	Team           Option
	Request        string
	// Minutes, Estimate, Cents, Unpriced: registrati, stimati per l'attività intera, costo e minuti senza tariffa.
	Minutes, Estimate, Cents, Unpriced int64
}

// HoursScope dice di chi sono le ore che la persona può leggere, se ne vede il costo e se qualcuna è rimasta fuori
// perché erano troppe.
type HoursScope struct {
	Who     string
	Cost    bool
	Partial bool
}

// HoursChart calcola un grafico sulle ore registrate nel periodo. Chi non vede i costi e apre un grafico che li
// conta, perché glielo hanno condiviso, riceve un grafico vuoto con la misura fra quelle chiuse.
func HoursChart(rows []Hours, spec Spec, scope HoursScope, today time.Time) (*Data, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(rows))
	unpriced := int64(0)
	for _, r := range rows {
		e := Entry{Item: Item{ID: r.ID, Ref: r.Ref, Title: r.Title, Note: r.Request}, Key: r.Key, Label: r.Label, Filter: r.Team, Num: float64(r.Minutes)}
		if spec.By == ByRequest {
			e.Note = r.Team.Label
		}
		switch spec.Measure {
		case MeasureCost:
			e.Num = float64(r.Cents)
			if spec.Filter == "" || r.Team.Key == spec.Filter {
				unpriced += r.Unpriced
			}
		case MeasureEstimate:
			e.Den = float64(r.Estimate)
		}
		e.Value = e.Num
		if spec.Measure == MeasureEstimate {
			e.Value = Percent(e.Num, e.Den)
		}
		e.Rank = e.Value
		entries = append(entries, e)
	}
	d := collect(entries, spec, layout{parts: true, first: spec.PeriodStart(today).Format(monthFormat), last: today.Format(monthFormat)})
	d.Scope, d.Unpriced, d.Partial = scope.Who, float64(unpriced), scope.Partial
	if !scope.Cost {
		d.Locked = []string{MeasureCost}
	}
	// Chi vede solo le proprie ore non ha team fra cui scegliere.
	if scope.Who == "own" {
		d.Filters = []Option{}
	}
	return d, nil
}
