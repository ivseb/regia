// Package vulns è il registro delle vulnerabilità: riceve i report e le SBOM, tiene i rilievi con
// il loro ciclo di vita, le eccezioni, i piani di rimedio, le dichiarazioni VEX e la politica delle
// scadenze.
//
// Nell'ordine dei sottopacchetti del modulo può importare solo quelli che lo precedono: core. Ciò
// che gli serve da quelli che seguono passa dall'interfaccia Upstream, se c'è.
package vulns
