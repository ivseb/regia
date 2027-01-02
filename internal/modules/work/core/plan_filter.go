package core

import "strconv"

// PlanFilter restringe board e backlog alle voci di alcuni piani di rilascio (IDs) o a quelle che non stanno in
// nessuno di essi (None). I piani sono quelli che chi guarda può leggere: li sceglie chi chiama, che conosce i permessi
// del modulo dei rilasci. Il valore zero non filtra.
type PlanFilter struct {
	IDs  []string
	None bool
}

// Predicate restituisce la condizione da aggiungere a una where (vuota senza filtro) e i parametri con quello nuovo in
// coda. column è la colonna con l'id della voce.
func (f PlanFilter) Predicate(column string, args []any) (string, []any) {
	if !f.None && f.IDs == nil {
		return "", args
	}
	args = append(append([]any{}, args...), f.IDs)
	not := ""
	if f.None {
		not = "not "
	}
	return " and " + not + "exists (select 1 from release_manual_items pi where pi.element_id = " + column +
		" and pi.removed_at is null and pi.plan_id = any($" + strconv.Itoa(len(args)) + "::uuid[]))", args
}
