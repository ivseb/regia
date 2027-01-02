/**
 * L'ordine delle voci dell'elenco per data. I change portano l'ora con il fuso, blocchi e rilasci solo il giorno: si
 * confrontano gli istanti, non i testi, che vicino alla mezzanotte darebbero un altro ordine.
 */
export const byInstant = (a: { at: string }, b: { at: string }): number => Date.parse(a.at) - Date.parse(b.at);
