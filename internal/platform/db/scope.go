package db

import "context"

type scopeKey struct{}
type scopeSelection struct {
	ID    string
	Admin bool
}

// WithScope associa la scelta alla richiesta, mai alla connessione del pool.
func WithScope(ctx context.Context, id string, admin bool) context.Context {
	return context.WithValue(ctx, scopeKey{}, scopeSelection{id, admin})
}

// ScopeOf restituisce il perimetro scelto per la richiesta con WithScope (l'identificativo della selezione di perimetro, che l'interfaccia manda nell'intestazione X-Regia-Scope o in scope_id), o la stringa vuota se la richiesta non ne ha.
func ScopeOf(ctx context.Context) string {
	selection, _ := ctx.Value(scopeKey{}).(scopeSelection)
	return selection.ID
}
