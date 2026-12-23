// Le frasi di «Pipeline»: che cosa fare in un'applicazione e da quanto aspetta.
import { tr } from "../../i18n/core";
import type { Broken, Line, Waiting } from "../../api/pipelinesApi";
import { warningText } from "../devsecops/Development";

export const daysBetween = (from: string, now: string): number =>
  Math.max(0, Math.floor((Date.parse(now) - Date.parse(from)) / 86_400_000));

export function whatToDo(l: Line): string {
  switch (l.state) {
    case "broken":
      return l.broken.length > 1 ? tr("pipelines.w.brokenMany", { count: l.broken.length }) : tr("pipelines.w.broken");
    case "review":
      return tr("pipelines.w.review", { count: l.review });
    case "fix":
      return tr("pipelines.w.fix", { count: l.fix });
    default:
      return l.going > 0 ? tr("pipelines.w.calm", { count: l.going }) : tr("pipelines.w.calmNone");
  }
}

/** Che cosa non passa, in quale parte e da quando. */
export function brokenText(b: Broken, now: string, many: boolean): string {
  const base = b.stage ? tr("pipelines.why.stage", { stage: b.stage }) : tr("pipelines.why.check");
  const what = many ? tr("pipelines.why.in", { what: base, service: b.service }) : base;
  const count = daysBetween(b.since, now);
  if (count === 0) return tr("pipelines.why.today", { what });
  return tr(b.at_least ? "pipelines.why.fromLeast" : "pipelines.why.from", { what, count });
}

/** Da quanto aspetta la cosa che dà il nome al gruppo. */
export function waitText(l: Line, now: string): string {
  if (!l.since) return "";
  const count = daysBetween(l.since, now);
  const one = (l.state === "review" ? l.review : l.fix) === 1;
  if (count === 0) return tr(one ? "pipelines.why.waitsToday" : "pipelines.why.oldestToday");
  return tr(one ? "pipelines.why.waits" : "pipelines.why.oldest", { count });
}

/** Il resto che aspetta, quando la riga parla già di altro. */
export function alsoText(l: Line): string {
  return [
    l.state === "broken" && l.review > 0 ? tr("pipelines.also.review", { count: l.review }) : "",
    l.state !== "fix" && l.fix > 0 ? tr("pipelines.also.fix", { count: l.fix }) : "",
  ]
    .filter(Boolean)
    .join(". ");
}

export const reasonText = (w: Waiting): string =>
  w.turn === "review" || !w.attention ? tr("pipelines.why.passed") : warningText(w.attention);
