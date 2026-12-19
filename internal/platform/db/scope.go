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

func ScopeOf(ctx context.Context) string {
	selection, _ := ctx.Value(scopeKey{}).(scopeSelection)
	return selection.ID
}
