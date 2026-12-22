// Package ops avvia le operazioni sulle pipeline (rilancio, rinnovo, merge, rimozione di un
// ambiente) attraverso i motori CI/CD e ne mostra lo stato.
//
// Nell'ordine dei sottopacchetti del modulo può importare solo quelli che lo precedono: core,
// vulns, plan, deploy. Ciò che gli serve da quelli che seguono passa dall'interfaccia Upstream, se
// c'è.
package ops
