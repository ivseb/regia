// Le unità che una persona guida: il nome della voce di menu e della pagina, e quali unità le si mostrano.
import type { OrgUnitNode } from "../../api";
import type { Key } from "../../i18n/core";
import { subtreeIds } from "./orgTree.ts";

/**
 * «Il mio reparto», o «I miei reparti» per chi ne guida più d'uno: «reparto» vale anche per divisioni e team, il tipo
 * vero si legge nella scheda. Chi guida soltanto programmi legge «programma», che è un'altra cosa.
 */
export function ledUnitsLabel(kinds: string[]): [Key, { count: number }] {
  const programs = kinds.length > 0 && kinds.every((k) => k === "program");
  return [programs ? "organization.mine.programs" : "organization.mine.units", { count: Math.max(kinds.length, 1) }];
}

/** Le unità guidate dalla persona e, con quelle sotto, tutte le unità in cui può assegnare incarichi. */
export function ledUnits(items: OrgUnitNode[], member: string | undefined) {
  const led = items.filter((u) => !!member && u.manager_id === member);
  const reach = new Set(led.flatMap((u) => [...subtreeIds(items, u.id)]));
  return { led, within: items.filter((u) => reach.has(u.id)) };
}
