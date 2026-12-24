package core

import "context"

type sharedReadsKey struct{}

type factKeysKey struct{}

// WithFactKeys limita ElementFacts ai fatti keys: gli altri possono mancare. Serve a chi valuta la stessa condizione
// su molti elementi, perché ogni fornitore interrogato costa più letture per elemento. nil toglie il limite.
func WithFactKeys(ctx context.Context, keys []string) context.Context {
	return context.WithValue(ctx, factKeysKey{}, keys)
}

// FactKeys dà i fatti chiesti con WithFactKeys; ok falso se servono tutti.
func FactKeys(ctx context.Context) (keys []string, ok bool) {
	keys, _ = ctx.Value(factKeysKey{}).([]string)
	return keys, keys != nil
}

// WithSharedReads prepara un contesto in cui le letture fatte con SharedRead si fanno una volta sola.
// Serve a chi calcola i fatti di molti elementi di fila: la rete delle dipendenze o il modello della
// continuità sono gli stessi per tutti. Vale solo per giri di sola lettura nella stessa transazione e per
// lo stesso attore: ciò che si scrive nel frattempo non si vedrebbe.
func WithSharedReads(ctx context.Context) context.Context {
	return context.WithValue(ctx, sharedReadsKey{}, map[any]any{})
}

// SharedRead legge un dato con load; in un contesto di WithSharedReads lo tiene per le chiamate successive con
// la stessa chiave. La chiave è un tipo privato di chi legge, come per i valori di un contesto.
func SharedRead[T any](ctx context.Context, key any, load func() (T, error)) (T, error) {
	kept, _ := ctx.Value(sharedReadsKey{}).(map[any]any)
	if v, ok := kept[key].(T); ok {
		return v, nil
	}
	v, err := load()
	if err == nil && kept != nil {
		kept[key] = v
	}
	return v, err
}

// HasSharedReads dice se il contesto viene da WithSharedReads: solo allora conviene leggere i dati di tutti
// gli elementi in una volta invece dei soli dati di quello chiesto.
func HasSharedReads(ctx context.Context) bool {
	_, ok := ctx.Value(sharedReadsKey{}).(map[any]any)
	return ok
}
