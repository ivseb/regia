// Package metrics calcola le metriche DORA, il cruscotto del servizio, il percorso dei rilasci e
// l'esito dei tentativi di correzione.
//
// Nell'ordine dei sottopacchetti del modulo può importare solo quelli che lo precedono: core,
// vulns, plan, deploy, ops, pipeline, devboard. Ciò che gli serve da quelli che seguono passa
// dall'interfaccia Upstream, se c'è.
package metrics
