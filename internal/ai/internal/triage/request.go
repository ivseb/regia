package triage

import (
	"fmt"
	"strings"

	"regia/internal/ai/internal/aisql"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/platform/clip"
)

// RequestText descrive la richiesta al modello: titolo, driver, obbligo normativo, unità e descrizione.
func RequestText(req *engine.Element, info aisql.IntakeRequestInfoRow, drivers demand.Drivers) string {
	driver, unit, deadline, mandatory := info.Driver, info.Unit, info.Deadline, info.IsMandatory
	var b strings.Builder
	fmt.Fprintf(&b, "titolo: %s\n", clip.Runes(req.Title, 500))
	if driver != "" {
		fmt.Fprintf(&b, "driver: %s\n", drivers.Label(driver))
	}
	if mandatory {
		b.WriteString("obbligo normativo: sì")
		if deadline != "" {
			b.WriteString(", scadenza " + deadline)
		}
		b.WriteString("\n")
	}
	if unit != "" {
		fmt.Fprintf(&b, "unità richiedente: %s\n", unit)
	}
	fmt.Fprintf(&b, "descrizione:\n%s", clip.Runes(strings.TrimSpace(req.BodyText), 6000))
	return b.String()
}
