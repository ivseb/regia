import type { CyclesSearch } from "./CyclesPage";

/** Che cosa dire quando l'elenco dei cicli è vuoto: se è un filtro a svuotarlo, compreso quello di partenza «Aperti», si dice. */
export type CyclesEmpty = "filtered" | "open" | "closed" | "none";

export function cyclesEmpty(s: CyclesSearch, status: string): CyclesEmpty {
  if (s.q || s.kind || s.app || s.progetto) return "filtered";
  return status === "all" ? "none" : status === "closed" ? "closed" : "open";
}
