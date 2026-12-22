// Package plan tiene i piani di rilascio e l'autorizzazione del cambio: finestre, blocchi dei
// rilasci e collegamento tra il cambio e la richiesta.
//
// Nell'ordine dei sottopacchetti del modulo può importare solo quelli che lo precedono: core,
// vulns. Ciò che gli serve da quelli che seguono passa dall'interfaccia Upstream, se c'è.
package plan
