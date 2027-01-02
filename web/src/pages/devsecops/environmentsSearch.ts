// L'indirizzo di «Ambienti» e le righe della matrice: quali filtri valgono per quale vista, e che cosa trova la ricerca.
import { searchFlag, searchText } from "../../routeSearch.ts";

export type Tipo = "production" | "others" | "all";

export type EnvironmentsSearch = {
  kind?: Tipo;
  app?: string;
  view?: "installations";
  /** I filtri di «Indirizzi ed esposizione». */
  q?: string;
  environment?: string;
  exposure?: string;
  platform?: string;
  team?: string;
  retired?: boolean;
};

export function validateEnvironmentsSearch(s: Record<string, unknown>): EnvironmentsSearch {
  if (s.view !== "installations")
    return { kind: (["production", "others", "all"] as const).find((k) => k === s.kind), app: searchText(s.app) };
  return {
    view: "installations",
    q: typeof s.q === "number" ? String(s.q) : searchText(s.q),
    environment: searchText(s.environment),
    exposure: searchText(s.exposure),
    platform: searchText(s.platform),
    team: searchText(s.team),
    retired: searchFlag(s.retired),
  };
}

/** Gli ambienti di partenza: la produzione, o tutto il percorso se la pagina è aperta su un'applicazione. */
export const startingKind = (s: EnvironmentsSearch): Tipo => (s.app ? "all" : "production");

/** La scelta uguale a quella di partenza non è un filtro: non si scrive. */
export const withKind = (s: EnvironmentsSearch, kind: Tipo): EnvironmentsSearch => ({
  ...s,
  kind: kind === startingKind(s) ? undefined : kind,
});

type Row = { title: string; ref: string | null; services: { name: string }[] };

/** Senza testo le righe in vista; con un testo si cerca in tutte, anche in quelle senza problemi tenute da parte. */
export function matrixRows<T extends Row>(all: readonly T[], shown: readonly T[], text: string): readonly T[] {
  const needle = text.trim().toLowerCase();
  if (!needle) return shown;
  return all.filter((a) => [a.title, a.ref, ...a.services.map((s) => s.name)].join(" ").toLowerCase().includes(needle));
}
