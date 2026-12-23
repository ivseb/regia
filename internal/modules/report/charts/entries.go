package charts

import (
	"cmp"
	"math"
	"slices"
)

// Entry è una voce già limitata a ciò che la persona vede: il gruppo in cui cade, la scelta del filtro a cui
// appartiene e quanto vale. Una voce può arrivare in più pezzi con lo stesso ID (vedi layout.parts).
type Entry struct {
	Item
	Key, Label string
	Filter     Option
	// Num e Den: un numero da sommare o da mediare, oppure la parte e l'intero di una percentuale.
	Num, Den float64
	// Rank ordina l'elenco, dal più alto.
	Rank float64
}

// layout dice come si riuniscono le voci di una fonte.
type layout struct {
	// order sono le chiavi dei gruppi in un ordine proprio (fasi, semafori); vuoto: dal valore più alto.
	order []string
	// first e last sono i mesi da mostrare anche senza voci; vuoti: dal primo all'ultimo che ne ha.
	first, last string
	// floor è il primo mese quando ciò che viene prima sta in EarlierMonths.
	floor string
	// parts: più voci con lo stesso ID sono pezzi della stessa cosa (le ore di un'attività in mesi diversi) e si
	// sommano nel totale. Altrimenti la stessa cosa sta in più gruppi e nel totale vale una volta.
	parts bool
}

// tally somma le voci di un gruppo.
type tally struct {
	label    string
	ids      map[string]bool
	num, den float64
}

func newTally(label string) *tally { return &tally{label: label, ids: map[string]bool{}} }

func (t *tally) add(e Entry) {
	t.ids[e.ID] = true
	t.num += e.Num
	t.den += e.Den
}

func (t *tally) value(measure string) float64 {
	switch measure {
	case MeasureAge, MeasureLate:
		if len(t.ids) == 0 {
			return 0
		}
		return math.Round(t.num / float64(len(t.ids)))
	case MeasureSpent, MeasureFailed, MeasureEstimate:
		return Percent(t.num, t.den)
	}
	return t.num
}

// Percent è quanto vale la parte sull'intero, con un decimale; senza intero vale zero.
func Percent(part, whole float64) float64 {
	if whole == 0 {
		return 0
	}
	return math.Round(part/whole*1000) / 10
}

// collect riunisce le voci nel grafico: gruppi, totale, filtri ed elenco del gruppo scelto.
func collect(entries []Entry, spec Spec, l layout) *Data {
	d := &Data{Groups: []Group{}, Items: []Item{}, Filters: filterOptions(entries)}
	groups := map[string]*tally{}
	total := newTally("")
	listed := map[string]int{}
	items := []Entry{}
	for _, e := range entries {
		if spec.Filter != "" && e.Filter.Key != spec.Filter {
			continue
		}
		g := groups[e.Key]
		if g == nil {
			g = newTally(e.Label)
			groups[e.Key] = g
		}
		g.add(e)
		if l.parts || !total.ids[e.ID] {
			total.add(e)
		} else {
			d.Overlap = true
		}
		if spec.Picked && e.Key != spec.Pick {
			continue
		}
		if i, ok := listed[e.ID]; !ok {
			listed[e.ID] = len(items)
			items = append(items, e)
		} else if l.parts {
			items[i].Value += e.Value
			items[i].Rank += e.Rank
		}
	}
	d.Total, d.Count, d.ItemCount = total.value(spec.Measure), len(total.ids), len(items)
	d.Part, d.Whole = shareOf(spec, total)
	for key, g := range groups {
		row := Group{Key: key, Label: g.label, Value: g.value(spec.Measure), Count: len(g.ids)}
		row.Part, row.Whole = shareOf(spec, g)
		d.Groups = append(d.Groups, row)
	}
	d.Groups = arrange(d.Groups, spec.By, l)
	slices.SortStableFunc(items, func(a, b Entry) int { return cmp.Compare(b.Rank, a.Rank) })
	for _, e := range items[:min(len(items), MaxItems)] {
		d.Items = append(d.Items, e.Item)
	}
	return d
}

// shareOf sono la parte e l'intero da cui nasce una percentuale; per le altre misure non ci sono.
func shareOf(spec Spec, t *tally) (part, whole float64) {
	if !spec.share() {
		return 0, 0
	}
	return t.num, t.den
}

// filterOptions sono le scelte del filtro che hanno almeno una voce, per nome: le sole utili.
func filterOptions(entries []Entry) []Option {
	out := []Option{}
	seen := map[string]bool{"": true}
	for _, e := range entries {
		if !seen[e.Filter.Key] {
			seen[e.Filter.Key] = true
			out = append(out, e.Filter)
		}
	}
	slices.SortFunc(out, func(a, b Option) int { return cmp.Compare(a.Label, b.Label) })
	return out
}

// arrange mette i mesi nel tempo, le fasi e i semafori nel loro ordine e il resto dal valore più alto.
func arrange(groups []Group, by string, l layout) []Group {
	if by == ByMonth {
		return spreadMonths(groups, l)
	}
	pos := func(g Group) int {
		if i := slices.Index(l.order, g.Key); i >= 0 {
			return i
		}
		return len(l.order)
	}
	slices.SortFunc(groups, func(a, b Group) int {
		if len(l.order) > 0 {
			return cmp.Or(pos(a)-pos(b), cmp.Compare(a.Label, b.Label))
		}
		return cmp.Or(cmp.Compare(b.Value, a.Value), cmp.Compare(a.Label, b.Label), cmp.Compare(a.Key, b.Key))
	})
	return groups
}
