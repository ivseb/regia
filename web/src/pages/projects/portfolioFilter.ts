// I filtri della mappa dei semafori.
import type { AreaSignal, PortfolioProject, Ref, Signals } from "../../api/projectsApi.ts";

const rank: Record<AreaSignal, number> = { hidden: 0, none: 0, green: 1, amber: 2, red: 3 };

export type PortfolioFilter = {
  program: string;
  signal: "" | "red" | "problems";
  area: "" | keyof Signals;
  text: string;
};

export function matches(p: PortfolioProject, f: PortfolioFilter): boolean {
  if (f.program === "-" && p.program) return false;
  if (f.program && f.program !== "-" && p.program?.id !== f.program) return false;
  if (f.signal === "red" && p.signal !== "red") return false;
  if (f.signal === "problems" && p.signal !== "red" && p.signal !== "amber") return false;
  if (f.area && rank[p.signals[f.area]] < 2) return false;
  const q = f.text.trim().toLowerCase();
  if (q && !`${p.key} ${p.title} ${p.project_manager ?? ""}`.toLowerCase().includes(q)) return false;
  return true;
}

/**
 * I filtri che valgono davvero. I programmi del menu sono quelli dei progetti elencati: uno scelto fra i chiusi sparisce
 * quando si torna ai soli aperti, e un filtro che non si vede non si può togliere.
 */
export const activeFilter = (f: PortfolioFilter, programs: Pick<Ref, "id">[]): PortfolioFilter =>
  f.program && !(f.program === "-" ? programs.length > 0 : programs.some((p) => p.id === f.program))
    ? { ...f, program: "" }
    : f;
