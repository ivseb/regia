import type { DocAsk } from "../../api/reportApi";

// Lo stato del documento prevale sul testo generico previsto per la fase.
export const toWrite = (d: DocAsk) =>
  d.status === "pending" && d.author && !!d.page_key && d.page_category !== "in_progress";

export function portalPriority(decisione: boolean, chiarimento: boolean, docs: DocAsk[], activeProject: boolean) {
  if (decisione) return "decisione";
  if (chiarimento) return "chiarimento";
  if (docs.some(toWrite)) return "documenti";
  if (activeProject) return "progetto";
  return "percorso";
}
