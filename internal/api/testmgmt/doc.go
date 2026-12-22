// Package testmgmt serve la gestione dei test sotto /api/v1/testing: piano, cicli, esecuzione, bug aperti dai passi,
// esiti JUnit e il supporto dell'AI, con le approvazioni dei cicli (/api/v1/approvals/steps). Richiede
// una sessione con organizzazione attiva; le regole sono in internal/modules/testmgmt.
package testmgmt
