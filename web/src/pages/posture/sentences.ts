// Le frasi della sintesi, uguali nella pagina e nel report: un numero, che cosa vuol dire, com'era prima.
import { tr, type Key } from "../../i18n/core";
import {
  count,
  decidable,
  expiring,
  LINES,
  onTime,
  outdated,
  requests,
  type LineKey,
  type Period,
  type Posture,
  type PostureSearch,
} from "./model";

export type Sentence = {
  key: LineKey;
  n: string;
  text: string;
  /** Il confronto o la conseguenza, in piccolo. */
  detail: string;
  /** Quante di queste aspettano chi guarda. */
  waiting: number;
  urgent: boolean;
};

const period = (o: Posture): Period => (o.days <= 30 ? 30 : o.days <= 90 ? 90 : 365);

function compared(n: number, before: number, p: Period): string {
  if (n === before) return tr(`posture.s.same.${p}`);
  return before === 0 ? tr(`posture.s.none.${p}`) : tr(`posture.s.before.${p}`, { count: before });
}

function trendDetail(o: Posture): { n: string; detail: string } {
  const { now, before } = onTime(o.trend, o.days);
  if (now.pct === null) {
    const year = onTime(o.trend, 365).now;
    return { n: `${year.pct}%`, detail: tr("posture.s.noDue", { onTime: year.onTime, due: year.due }) };
  }
  const base = tr("posture.s.trend", { onTime: now.onTime, due: now.due });
  if (before.pct === null) return { n: `${now.pct}%`, detail: base };
  const k = now.pct === before.pct ? "equal" : now.pct > before.pct ? "better" : "worse";
  return { n: `${now.pct}%`, detail: `${base} ${tr(`posture.s.${k}`, { pct: before.pct })}` };
}

function detail(o: Posture, key: LineKey): string {
  const p = period(o);
  switch (key) {
    case "exploited":
      return compared(o.exploited.length, o.exploited_before, p);
    case "unapproved":
      return `${tr(`posture.s.in.${p}`)} ${
        o.unapproved_before ? tr("posture.s.prev", { count: o.unapproved_before }) : tr("posture.s.prevNone")
      }`;
    case "coverage":
      return tr("posture.s.coverage", { total: o.coverage.length });
    case "reach":
      return o.reach.soon ? tr("reach.lineSoon", { count: o.reach.soon }) : tr("reach.lineCalm");
    case "expiring":
      return tr(expiring(o).some(outdated) ? "posture.s.outdated" : "posture.s.expiring");
    case "requests":
    case "closures":
    case "silent":
      return tr(`posture.s.${key}`);
    case "trend":
      return trendDetail(o).detail;
  }
}

function waiting(o: Posture, key: LineKey): number {
  const mine = decidable(o);
  if (key === "requests") return requests(o).filter((w) => w.can_decide).length;
  if (key === "closures") return o.closures.filter((c) => c.can_decide).length;
  if (key === "exploited")
    return o.exploited.filter((x) => x.problems.some((p) => mine.some((w) => w.id === p.waiver))).length;
  return 0;
}

/** Le righe da mostrare, dalla più urgente; quelle a zero non ci sono. */
export function sentences(o: Posture, s: PostureSearch): Sentence[] {
  const important = (key: LineKey) => !s.all && (key === "exploited" || key === "coverage");
  return LINES.filter((key) => count(o, key) > 0).map((key) => {
    const n = count(o, key);
    const name = key === "expiring" && expiring(o).some(outdated) ? "outdated" : key;
    return {
      key,
      n: key === "trend" ? trendDetail(o).n : String(n),
      text:
        key === "reach"
          ? tr("reach.line", { count: n })
          : tr(`posture.l.${name}${important(key) ? "Important" : ""}` as Key, { count: n }),
      detail: detail(o, key),
      waiting: waiting(o, key),
      urgent: key === "exploited" || key === "reach",
    };
  });
}
