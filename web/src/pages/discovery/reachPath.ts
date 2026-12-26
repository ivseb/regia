import type { Lookup, ReachApp } from "../../api/discoveryAssistantApi";

/** Le strade da disegnare: le applicazioni di partenza e poi, per ogni loro vicina, tutto ciò che si raggiunge da lì. */
export function roads(apps: ReachApp[]): ReachApp[][] {
  const down = (from: ReachApp): ReachApp[] => [
    from,
    ...apps.filter((a) => a.from === from.id && a.level > from.level).flatMap(down),
  ];
  const starts = apps.filter((a) => a.level === 0);
  return [starts, ...apps.filter((a) => a.level === 1).map(down)].filter((road) => road.length);
}
export const withVerdict = (apps: ReachApp[], verdict: ReachApp["verdict"]) =>
  apps.filter((a) => a.verdict === verdict);
/** Le ricerche finite che hanno trovato qualcosa da cambiare, dalla più recente. */
export const reachesToSend = (lookups: Lookup[]) =>
  lookups
    .filter((l) => l.state === "done" && l.result.reach && withVerdict(l.result.reach.apps, "change").length)
    .sort((a, b) => b.asked.localeCompare(a.asked));
