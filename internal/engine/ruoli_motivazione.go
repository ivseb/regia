package engine

import "context"

// Motivazione dei cambi di ruolo (verifica di usabilità, rifiniture dopo la quarta ondata).
//
// Chi cambia o toglie un ruolo dall'editor della scheda scrive perché: la motivazione finisce nella
// storia dell'elemento (nella voce «stakeholder» o «stakeholder_removed», campo reason) e nel
// registro. La porta il contesto, così vale anche per il PM e il program manager, che passano da
// projects.SetManager senza un parametro in più. Le assegnazioni delle regole del processo e
// l'assegnazione di un ruolo vuoto non la chiedono: chi chiama non la mette e la voce resta com'era.

type roleReasonKey struct{}

// WithRoleReason lega al contesto la motivazione del cambio di ruolo.
func WithRoleReason(ctx context.Context, reason string) context.Context {
	if reason == "" {
		return ctx
	}
	return context.WithValue(ctx, roleReasonKey{}, reason)
}

// roleReason è la motivazione del cambio di ruolo legata al contesto ("" = nessuna).
func roleReason(ctx context.Context) string {
	r, _ := ctx.Value(roleReasonKey{}).(string)
	return r
}

// withReason aggiunge la motivazione del contesto ai dati di una voce della storia. Senza dati e senza
// motivazione restituisce nil (non una mappa nil: nella storia sarebbe «null»).
func withReason(ctx context.Context, m map[string]any) any {
	r := roleReason(ctx)
	if r == "" {
		if m == nil {
			return nil
		}
		return m
	}
	if m == nil {
		m = map[string]any{}
	}
	m["reason"] = r
	return m
}
