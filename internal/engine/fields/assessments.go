package fields

import (
	"context"
)

// Punti di ingresso per il modulo delle valutazioni: scrivere i campi di un elemento a nome di
// una valutazione conclusa e far scattare le regole «review:<tipo>» del suo processo.

// OriginKey è la chiave con cui il contesto porta l'origine di una scrittura di sistema.
type OriginKey struct{}

// OriginOf è l'origine di una scrittura di sistema (es. «valutazione VAL-12»), se c'è.
func OriginOf(ctx context.Context) string {
	s, _ := ctx.Value(OriginKey{}).(string)
	return s
}
