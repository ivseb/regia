package db

import "context"

type areaKey struct{}
type areaSelection struct {
	ID    string
	Admin bool
}

// WithArea associa la scelta alla richiesta, mai alla connessione del pool.
func WithArea(ctx context.Context, id string, admin bool) context.Context {
	return context.WithValue(ctx, areaKey{}, areaSelection{id, admin})
}

func AreaOf(ctx context.Context) string {
	selection, _ := ctx.Value(areaKey{}).(areaSelection)
	return selection.ID
}
