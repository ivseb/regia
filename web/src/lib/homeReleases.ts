// I rilasci previsti nella pagina iniziale: quelli da oggi in avanti e quelli la cui data è già passata.
import type { ReleaseFilter, ReleaseList, ReleaseRow } from "../api/releasesApi";

type R = Pick<ReleaseRow, "application" | "service" | "version" | "planned_for">;

export const releaseName = (r: R) => `${r.application || r.service} ${r.version}`.trim();

const PAGE = 200;

/**
 * Tutti i rilasci previsti. Il server li dà a pagine dal più lontano: fermandosi alla prima mancherebbero proprio i
 * prossimi e quelli in ritardo.
 */
export async function allPlanned(
  read: (f: ReleaseFilter) => Promise<Pick<ReleaseList, "items" | "truncated">>,
): Promise<ReleaseRow[]> {
  const items: ReleaseRow[] = [];
  for (;;) {
    const page = await read({ status: "planned", limit: PAGE, offset: items.length });
    items.push(...page.items);
    if (!page.truncated || page.items.length === 0) return items;
  }
}

/** In ordine di data; quelli senza una data stanno in fondo. */
export function upcoming<T extends R>(items: T[], today: string): { next: T[]; late: T[] } {
  const day = (r: T) => r.planned_for?.slice(0, 10) ?? "9999";
  const sorted = [...items].sort((a, b) => day(a).localeCompare(day(b)));
  return { next: sorted.filter((r) => day(r) >= today), late: sorted.filter((r) => day(r) < today) };
}

/** Il nome di un'applicazione senza il codice che lo precede («ARC-1 Dogana»): nelle barre lo spazio serve al nome. */
export const withoutKey = (name: string) => name.replace(/^[A-Z][A-Z0-9]*-\d+\s+/, "");
