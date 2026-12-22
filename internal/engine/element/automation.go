package element

import (
	"context"

	"regia/internal/engine/core"
)

// --- Esecuzione in corso ---

// RuleRun descrive l'esecuzione di una regola: le azioni la leggono dal contesto (modelli di
// testo, storia, audit). I moduli la leggono con RunOf.
type RuleRun struct {
	Rule       core.Rule
	ProcessID  string
	VersionID  string
	Version    int
	Event      string
	Occurrence string
	Facts      core.Facts
	// System: l'esecuzione viene dal lavoratore (a tempo o periodica), senza una persona.
	System bool
	Today  string // AAAA-MM-GG nel fuso del tenant
}

// RunKey è la chiave con cui il contesto porta l'esecuzione di regola in corso.
type RunKey struct{}

// RunOf restituisce l'esecuzione di regola in corso, se c'è.
func RunOf(ctx context.Context) (*RuleRun, bool) {
	r, ok := ctx.Value(RunKey{}).(*RuleRun)
	return r, ok
}

// Payload è la parte comune delle voci della storia e dell'audit di un'esecuzione, in forma di mappa
// per i chiamanti che vi aggiungono chiavi proprie (record è la versione tipizzata).
func (r *RuleRun) Payload() map[string]any {
	p := map[string]any{"rule": r.Rule.Name, "key": r.Rule.Key, "event": r.Event, "version": r.Version}
	if r.ProcessID != "" {
		p["process_id"] = r.ProcessID
	}
	if r.Occurrence != "" {
		p["occurrence"] = r.Occurrence
	}
	if r.System {
		p["system"] = true
	}
	return p
}
