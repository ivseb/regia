// Package deploy riceve dalle pipeline servizi, ambienti, rilasci e deploy, e ne tiene la
// configurazione, l'inventario e l'unione in prodotti.
//
// Nell'ordine dei sottopacchetti del modulo può importare solo quelli che lo precedono: core,
// vulns, plan. Ciò che gli serve da quelli che seguono passa dall'interfaccia Upstream, se c'è.
package deploy
