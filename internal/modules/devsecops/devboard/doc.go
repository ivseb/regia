// Package devboard compone le lavagne per servizio: esecuzioni, rami in sviluppo, installazioni per
// ambiente e matrice degli ambienti per applicazione.
//
// Nell'ordine dei sottopacchetti del modulo può importare solo quelli che lo precedono: core,
// vulns, plan, deploy, ops, pipeline. Ciò che gli serve da quelli che seguono passa
// dall'interfaccia Upstream, se c'è.
package devboard
