package program

// OutOfTolerance elenca gli ambiti fuori tolleranza di un progetto: tempi, budget e qualità se rossi, perimetro
// se è cambiato rispetto alla baseline. Vuoto se il progetto è dentro.
func (sg Signals) OutOfTolerance() []string {
	out := []string{}
	if sg.Schedule == "red" {
		out = append(out, "schedule")
	}
	if sg.Budget == "red" {
		out = append(out, "budget")
	}
	if sg.Scope == "red" || sg.Scope == "amber" {
		out = append(out, "scope")
	}
	if sg.Quality == "red" {
		out = append(out, "quality")
	}
	return out
}
