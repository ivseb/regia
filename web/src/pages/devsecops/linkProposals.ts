/**
 * Le proposte tra le righe in vista di un collegamento (repository, servizi, progetti): «scegli tutte» e la conferma
 * valgono solo per ciò che si vede, non per le righe nascoste dal filtro.
 */
export function proposals(
  visible: readonly { id: string; status: string }[],
  chosen: readonly string[],
): { proposed: string[]; picked: string[] } {
  const proposed = visible.filter((r) => r.status === "suggested").map((r) => r.id);
  return { proposed, picked: proposed.filter((id) => chosen.includes(id)) };
}
