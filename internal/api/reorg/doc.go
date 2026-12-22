// Package reorg serve le riorganizzazioni dell'albero sotto /api/v1/org/reorgs: bozze con data di efficacia,
// anteprima di chi guadagna o perde accesso, programmazione e annullamento, più la lettura di chi
// vedeva un elemento in una data (/api/v1/elements/{id}/viewers-at). Richiede una sessione con
// organizzazione attiva; l'anteprima e l'applicazione sono in internal/modules/reorg.
package reorg
