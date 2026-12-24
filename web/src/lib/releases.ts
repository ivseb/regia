// Le regole di lettura di «Rilasci e certificazioni»: a chi tocca muoversi, in che ordine, che cosa si vede per primo.
// I rilasci li compone il server (internal/modules/devsecops/release), già dal più recente.
import type { Componente, Rilascio } from "../api/panelsApi";
import { matches } from "./posture.ts";

export const RELEASE_TURNS = ["partial", "approve", "install", "prepare", "done"] as const;
export type ReleaseTurn = (typeof RELEASE_TURNS)[number];

export const replaced = (g: Pick<Rilascio, "components">): boolean => g.components.some((c) => !!c.replaced?.length);

export function turnOf(g: Rilascio): ReleaseTurn {
  const stage = (k: Rilascio["phases"][number]["key"]) => g.phases.find((f) => f.key === k)?.done;
  if (replaced(g)) return "partial";
  if (g.done) return "done";
  if ((stage("installed") ?? 0) > 0) return "partial";
  if ((stage("prepared") ?? 0) < 1) return "prepare";
  // Senza la fase dell'approvazione non si aspetta nessuna firma.
  return (stage("approved") ?? 1) < 1 ? "approve" : "install";
}

const words = (g: Rilascio): string =>
  [
    g.title,
    g.change,
    g.request?.key,
    g.request?.title,
    ...g.assets.map((a) => a.title),
    ...g.components.flatMap((c) => [c.service, c.application, c.application_ref, c.to]),
    ...g.expected.flatMap((e) => [e.name, e.application, e.application_ref, e.version]),
  ].join(" ");

export const releasesMatching = (groups: Rilascio[], q: string): Rilascio[] =>
  q.trim() ? groups.filter((g) => matches(words(g), q)) : groups;

export const byReleaseTurn = (groups: Rilascio[]): { turn: ReleaseTurn; items: Rilascio[] }[] =>
  RELEASE_TURNS.map((turn) => ({ turn, items: groups.filter((g) => turnOf(g) === turn) })).filter(
    (x) => x.items.length > 0,
  );

const worse = (c: Componente): boolean => c.before !== null && c.after !== null && c.after > c.before;

/** Quanto un componente chiede di essere guardato: prima chi torna indietro o peggiora, poi chi manca, poi gli altri. */
const weight = (c: Componente): number =>
  c.downgrade || worse(c) ? 0 : c.installed.length === 0 ? 1 : c.proofs.some((p) => !p.ok) ? 2 : 3;

export const componentsFirst = (components: Componente[]): Componente[] =>
  components
    .map((c, i) => ({ c, i, w: weight(c) }))
    .sort((a, b) => a.w - b.w || a.i - b.i)
    .map((x) => x.c);
