package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/clip"
)

const (
	requestBodyRunes  = 4000
	requestFieldRunes = 5000
)

// RequestText descrive una richiesta al modello: chiave, fase, unità che chiede e richiedente se si sanno, descrizione e
// campi di testo. Che cosa si chiede sta soprattutto nei campi (obiettivi, requisiti, perimetro): la descrizione da sola
// non basta.
func RequestText(ctx context.Context, tx pgx.Tx, eng *engine.Service, req *engine.Element, unit, requester string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "richiesta: %s «%s» · fase: %s\n", req.Key, req.Title, req.State)
	if unit != "" {
		fmt.Fprintf(&b, "unità richiedente: %s\n", unit)
	}
	if requester != "" {
		fmt.Fprintf(&b, "richiedente: %s\n", requester)
	}
	block := func(name, text string, max int) {
		fmt.Fprintf(&b, "%s:\n  %s\n", name, strings.ReplaceAll(clip.Runes(strings.TrimSpace(text), max), "\n", "\n  "))
	}
	block("descrizione", req.BodyText, requestBodyRunes)
	fields, err := eng.FieldViews(ctx, tx, req)
	if err != nil {
		return "", err
	}
	for _, f := range fields {
		if text, ok := f.Value.(string); ok && f.DataType == "text" && f.Visible && !f.Archived && strings.TrimSpace(text) != "" {
			block(f.Name, text, requestFieldRunes)
		}
	}
	return b.String(), nil
}
