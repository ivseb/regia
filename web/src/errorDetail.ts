// Il dettaglio di un errore di validazione del server comincia con il nome tecnico del
// campo («state: la fase…», «week: …»): il campo arriva anche a parte (`field`), quindi
// all'utente si mostra solo la frase.

/** Il dettaglio senza il prefisso «<field>: », se c'è; altrimenti il dettaglio così com'è. */
export function withoutField(detail: string, field?: string | null): string {
  if (!field) return detail;
  const prefix = `${field}: `;
  if (!detail.startsWith(prefix)) return detail;
  const rest = detail.slice(prefix.length);
  return rest.trim() === "" ? detail : rest;
}
