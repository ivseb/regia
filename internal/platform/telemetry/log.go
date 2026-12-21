package telemetry

import (
	"fmt"
	"log/slog"
)

// LogAttribute lascia visibile il tipo dell'errore, mai il messaggio del
// driver o del fornitore che può contenere valori inviati dalla persona.
func LogAttribute(_ []string, a slog.Attr) slog.Attr {
	switch a.Key {
	case "ip", "email", "url", "path", "token", "attachment", "work_log", "element", "element_id", "body", "payload":
		return slog.Attr{}
	}
	if err, ok := a.Value.Any().(error); ok {
		return slog.String(a.Key+"_type", fmt.Sprintf("%T", err))
	}
	return a
}
