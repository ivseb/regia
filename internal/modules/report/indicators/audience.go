package indicators

import (
	"slices"

	"regia/internal/engine"
)

// Un indicatore riguarda un'area di lavoro (rbac.MenuAreas): lo legge chi lavora lì. Senza area riguarda tutti.

// ForPerson tiene gli indicatori attivi che riguardano le aree della persona. L'area dice a chi serve, non è un
// permesso: quello sui dati lo controllano già Indicators e GetIndicator.
func ForPerson(all []*IndicatorView, areas []string) []*IndicatorView {
	out := []*IndicatorView{}
	for _, in := range all {
		if in.Enabled && (in.Area == "" || slices.Contains(areas, in.Area)) {
			out = append(out, in)
		}
	}
	return out
}

// mayRead dice se la persona può leggere i dati che l'indicatore conta: un totale racconta quanto l'elenco.
func (s *Service) mayRead(in *IndicatorView, actor engine.Actor) bool {
	ok := func(ref *MeasureRef) bool {
		if ref == nil {
			return true
		}
		m, found := s.MeasureByName(ref.Measure)
		return !found || m.Read == "" || actor.Has(m.Read)
	}
	return ok(&in.Numerator) && ok(in.Denominator)
}

// readable toglie gli indicatori che la persona non può leggere. A chi li configura restano, senza i valori.
func (s *Service) readable(all []*IndicatorView, actor engine.Actor) []*IndicatorView {
	out := make([]*IndicatorView, 0, len(all))
	for _, in := range all {
		if !s.mayRead(in, actor) {
			if !CanConfigureIndicators(actor) {
				continue
			}
			in.Current, in.History, in.Parts = nil, nil, nil
		}
		out = append(out, in)
	}
	return out
}
