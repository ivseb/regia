// Le pagine dell'elenco dei problemi di un fornitore: logica pura, provata in web/test/problemPages.test.ts.
import type { Item } from "../../api/vulnApi";

export type ProblemPage = { items: Item[]; total: number };

/** Da dove riprende la pagina dopo; assente quando i problemi sono già tutti in elenco. */
export function nextOffset(pages: readonly ProblemPage[]): number | undefined {
  const read = pages.reduce((n, p) => n + p.items.length, 0);
  const last = pages.at(-1);
  return last && last.items.length > 0 && read < last.total ? read : undefined;
}

/**
 * I problemi di tutte le pagine lette. Fra una pagina e l'altra un problema può cambiare posto (qualcuno
 * lo chiude, cambia una scadenza): chi compare due volte si mostra una volta sola.
 */
export function problemsOf(pages: readonly ProblemPage[]): ProblemPage {
  const byId = new Map(pages.flatMap((p) => p.items).map((v) => [v.id, v]));
  return { items: [...byId.values()], total: pages.at(-1)?.total ?? 0 };
}
