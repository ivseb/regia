import type { PlanItem } from "../../api/projectsApi";
import { violated, type Span } from "./plan-logic";

/** Frecce: fine→inizio (fs), inizio→inizio (ss), fine→fine (ff); in rosso tratteggiato quelle non rispettate. */
export function Arrows({
  items,
  spans,
  yOf,
  xOf,
  px,
  width,
  height,
  crit,
}: {
  items: PlanItem[];
  spans: Map<string, Span>;
  yOf: Map<string, number>;
  xOf: (d: number) => number;
  px: number;
  width: number;
  height: number;
  crit: Set<string>;
}) {
  const byId = new Map(items.map((item) => [item.id, item]));
  const paths: { d: string; bad: boolean; hot: boolean; k: string }[] = [];
  for (const it of items) {
    const ts = spans.get(it.id);
    if (!ts || !yOf.has(it.id)) continue;
    const dms = it.kind === "milestone";
    for (const dep of it.deps) {
      const ps = spans.get(dep.id);
      const pit = byId.get(dep.id);
      if (!ps || !pit || !yOf.has(dep.id)) continue;
      const pms = pit.kind === "milestone";
      // Punti di attacco: i rombi stanno al centro del giorno.
      const startX = (s: Span, ms: boolean) => xOf(s.s) + (ms ? px / 2 : 0);
      const endX = (s: Span, ms: boolean) => (ms ? xOf(s.s) + px / 2 : xOf(s.e) + px);
      const y1 = yOf.get(dep.id)!;
      const y2 = yOf.get(it.id)!;
      let d: string;
      if (dep.kind === "ss") {
        const x1 = startX(ps, pms);
        const x2 = startX(ts, dms);
        const lx = Math.min(x1, x2) - 10;
        d = `M${x1},${y1} H${lx} V${y2} H${x2 - 2}`;
      } else if (dep.kind === "ff") {
        const x1 = endX(ps, pms);
        const x2 = endX(ts, dms);
        const rx = Math.max(x1, x2) + 10;
        d = `M${x1},${y1} H${rx} V${y2} H${x2 + 2}`;
      } else {
        const x1 = endX(ps, pms);
        const x2 = startX(ts, dms);
        const bend = Math.max(x1 + 8, Math.min(x2 - 8, x1 + 16));
        d =
          x2 - 8 >= x1 + 8
            ? `M${x1},${y1} H${bend} V${y2} H${x2 - 2}`
            : `M${x1},${y1} h8 V${(y1 + y2) / 2} H${x2 - 10} V${y2} H${x2 - 2}`;
      }
      paths.push({
        d,
        bad: violated(ps, ts, dms, dep.kind, dep.lag),
        hot: crit.has(it.id) && crit.has(dep.id),
        k: dep.id + it.id + dep.kind,
      });
    }
  }
  return (
    <svg className="pointer-events-none absolute top-0 left-0 z-[5]" width={width} height={height} aria-hidden="true">
      <defs>
        {["muted", "fg", "danger"].map((c) => (
          <marker
            key={c}
            id={`parrow-${c}`}
            viewBox="0 0 8 8"
            refX="7"
            refY="4"
            markerWidth="7"
            markerHeight="7"
            orient="auto"
          >
            <path d="M0,0 L8,4 L0,8 z" fill={`var(--${c})`} />
          </marker>
        ))}
      </defs>
      {paths.map((p) => (
        <path
          key={p.k}
          d={p.d}
          fill="none"
          stroke={p.bad ? "var(--danger)" : p.hot ? "var(--fg)" : "var(--muted)"}
          strokeWidth={p.hot ? 1.75 : 1.25}
          strokeDasharray={p.bad ? "4 3" : undefined}
          markerEnd={`url(#parrow-${p.bad ? "danger" : p.hot ? "fg" : "muted"})`}
        />
      ))}
    </svg>
  );
}
