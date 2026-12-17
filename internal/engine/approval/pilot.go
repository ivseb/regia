package approval

import "slices"

// CoveredBy ripete il controllo di firme indipendenti e quorum limitandolo
// alle persone del pilota. Non modifica l'anteprima o le regole pubblicate.
func (r Route) CoveredBy(active map[string]bool) bool {
	entries := slices.Clone(r.Entries)
	for i := range entries {
		d := &entries[i]
		d.eligible = slices.DeleteFunc(slices.Clone(d.eligible), func(id string) bool { return !active[id] })
		d.Gap = len(d.eligible) < max(1, d.Quorum)
	}
	return !coverageGap(entries)
}
