// Package shared contiene ciò che gli altri pacchetti di internal/api condividono: lo stato dell'istanza (State) con
// i servizi, le funzioni di ingresso che fissano chi può chiamare una rotta (InTenant, Can, AdminOnly,
// AdminSession, PlatformAdmin, InternalOnly), l'identità della richiesta, gli errori e i problemi
// uniformi, la paginazione, il flusso degli eventi in tempo reale, la cache e il perimetro. Non
// definisce rotte di un'area: ognuna ha il suo pacchetto.
package shared
