// Package pipeline confronta le pipeline con la politica dell'organizzazione e riceve controlli,
// commit, scansioni del codice e workflow.
//
// Nell'ordine dei sottopacchetti del modulo può importare solo quelli che lo precedono: core,
// vulns, plan, deploy, ops. Ciò che gli serve da quelli che seguono passa dall'interfaccia
// Upstream, se c'è.
package pipeline
