// Package release è il catalogo dei rilasci: elementi, lavagna, certificazione, fascicolo per il
// CAB, prove per artefatto, ambito di competenza e calendario dei cambi.
//
// Nell'ordine dei sottopacchetti del modulo può importare solo quelli che lo precedono: core,
// vulns, plan, deploy, ops, pipeline, devboard, metrics, gate. Ciò che gli serve da quelli che
// seguono passa dall'interfaccia Upstream, se c'è.
package release
