// Le regole di lettura di «Servizi esterni»: filtri e gruppi. A che punto è ognuno e che cosa gli manca lo dice il server
// (internal/modules/externals).
import type { External, ExternalState, GapCode, Way } from "../api/externalsApi";
import { matches } from "./posture.ts";
import { searchFlag, searchText } from "../routeSearch.ts";

export const EXTERNAL_STATES: readonly ExternalState[] = ["new", "fix", "ok", "retired", "ours"];
export const WAYS = ["saas", "call", "page"] as const;
export type ExternalsSearch = { q?: string; area?: string; way?: Exclude<Way, "">; mine?: true };

export const validateExternals = (s: Record<string, unknown>): ExternalsSearch => ({
  q: searchText(s.q),
  area: searchText(s.area),
  way: WAYS.find((w) => w === s.way),
  mine: searchFlag(s.mine) || undefined,
});
export const externalsFiltered = (s: ExternalsSearch): boolean => !!(s.q || s.area || s.way || s.mine);

const words = (x: External): string =>
  [
    x.name,
    x.provider,
    x.purpose,
    x.owner,
    x.people,
    x.data,
    ...x.addresses,
    ...x.loose,
    ...x.uses.flatMap((u) => [u.title, u.key]),
  ].join(" ");

export const externalsWithin = (items: External[], s: ExternalsSearch): External[] =>
  items.filter(
    (x) =>
      (!s.area || x.uses.some((u) => u.area_id === s.area)) &&
      (!s.way || x.way === s.way) &&
      (!s.mine || x.yours) &&
      (!s.q || matches(words(x), s.q)),
  );

export const externalsByState = (items: External[]): { state: ExternalState; items: External[] }[] =>
  EXTERNAL_STATES.map((state) => ({ state, items: items.filter((x) => x.state === state) })).filter(
    (g) => g.items.length > 0,
  );

/** Ciò che manca davvero, senza quello che va bene così. */
export const openGaps = (x: External): GapCode[] => x.gaps.filter((g) => !g.accepted).map((g) => g.code);
/** Ciò che si risolve scrivendo la scheda; il resto si risolve fuori da Regia, o decidendo che va bene così. */
const WRITTEN: readonly GapCode[] = ["owner", "data", "deal", "region", "unused"];
const RENEWED: readonly GapCode[] = ["expired", "expiring"];
export const canWriteAway = (x: External): boolean =>
  openGaps(x).some((g) => WRITTEN.includes(g) || (RENEWED.includes(g) && !x.agreement.from_registry));
export const canAccept = (x: External): boolean => openGaps(x).length > 0 && !openGaps(x).includes("back");
/** Una richiesta che aspetta ancora qualcuno. */
export const asking = (x: External): boolean =>
  !!x.ask && !x.ask.settled_at && (x.state === "new" || x.state === "fix");

/** Tolto: qualcuno l'ha solo detto, o un controllo conferma che non c'è più. */
export function retirement(x: External): "said" | "waits" | "checked" {
  if (!x.found) return "said";
  return x.still_found ? "waits" : "checked";
}
