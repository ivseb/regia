// Quali collegamenti mostra un diagramma: un elenco vuoto vuol dire «tutti», come lo salva il server.

/** I tipi accesi dopo aver toccato una casella. L'ultimo acceso non si spegne: l'elenco vuoto li riaccenderebbe tutti. */
export function toggleLinkType(all: readonly string[], shown: readonly string[], key: string, on: boolean): string[] {
  const now = shown.length === 0 ? all : shown;
  const next = on ? [...now.filter((k) => k !== key), key] : now.filter((k) => k !== key);
  if (next.length === 0) return [...now];
  return next.length === all.length ? [] : next;
}

export const isLastLink = (all: readonly string[], shown: readonly string[], key: string) =>
  shown.length === 0 ? all.length === 1 : shown.length === 1 && shown[0] === key;
