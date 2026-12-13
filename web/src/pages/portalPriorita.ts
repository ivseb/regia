import type { DocAsk } from "../reportApi";

// Lo stato del documento prevale sul testo generico previsto per la fase.
export const daScrivere = (d: DocAsk) =>
  d.status === "pending" && d.author && !!d.page_key && d.page_category !== "in_progress";

export function prioritaPortale(decisione: boolean, chiarimento: boolean, docs: DocAsk[], progettoAttivo: boolean) {
  if (decisione) return "decisione";
  if (chiarimento) return "chiarimento";
  if (docs.some(daScrivere)) return "documenti";
  if (progettoAttivo) return "progetto";
  return "percorso";
}
