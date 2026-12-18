//go:build devtools

package main

// Registra i comandi «regia dev» (finti connettori, scenari d'esempio) e «regia bench» (misure di
// prestazione). Senza il tag devtools non esistono: gli strumenti di sviluppo restano fuori dal
// binario di produzione (AGENTS.md).
func init() {
	devCommands["dev"] = cmdDev
	devCommands["bench"] = cmdBench
}
