// Package deadlines serve ciò che si scade: le classi di deroga (/api/v1/waiver-classes), le deroghe ai requisiti e alle
// vulnerabilità e la coda unica delle scadenze (/api/v1/deadlines), a cui ogni area aggiunge le sue.
// Richiede una sessione con organizzazione attiva; la coda e le classi sono in
// internal/modules/deadlines, mentre le deroghe vere stanno nei moduli requirements e devsecops.
package deadlines
