// Package remedy guida la bonifica delle vulnerabilità: campagne, correzioni, interventi,
// preparazione, aggiornamenti delle dipendenze e terze parti.
//
// Nell'ordine dei sottopacchetti del modulo può importare solo quelli che lo precedono: core,
// vulns, plan, deploy, ops, pipeline, devboard, metrics, gate, release. Ciò che gli serve da quelli
// che seguono passa dall'interfaccia Upstream, se c'è.
package remedy
