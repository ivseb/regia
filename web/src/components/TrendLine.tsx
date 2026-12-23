// Una misura nel tempo, in SVG senza librerie: assi leggeri, il valore del punto scelto con il puntatore o con le
// frecce, l'ultimo punto in evidenza. I tratti senza dati restano vuoti: non sono zero.
import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { ceiling } from "../lib/dashboard";

const M = { top: 12, right: 14, bottom: 24 };
const HEIGHT = 200;

export type Point = { key: string; label: string; short: string; value: number | null };

export function TrendLine({
  points,
  label,
  format,
  axis,
  picked,
  onPick,
}: {
  points: Point[];
  label: string;
  format: (v: number) => string;
  /** Il valore scritto accanto alla griglia, più corto. */
  axis: (v: number) => string;
  picked?: string;
  onPick?: (key: string) => void;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(0);
  const [active, setActive] = useState<number | null>(null);
  useEffect(() => {
    if (!box.current) return;
    const o = new ResizeObserver(([e]) => setW(Math.round(e.contentRect.width)));
    o.observe(box.current);
    return () => o.disconnect();
  }, []);
  const n = points.length;
  const max = ceiling(Math.max(0, ...points.map((p) => p.value ?? 0)));
  const ticks = [0, max / 2, max];
  const left = Math.max(...ticks.map((v) => axis(v).length)) * 7 + 12;
  const iw = Math.max(1, w - left - M.right);
  const ih = HEIGHT - M.top - M.bottom;
  const step = n > 1 ? iw / (n - 1) : iw;
  const x = (i: number) => (n > 1 ? left + i * step : left + iw / 2);
  const y = (v: number) => M.top + ih - (v / max) * ih;
  const last = points.reduce((a, p, i) => (p.value === null ? a : i), -1);
  const chosen = points.findIndex((p) => p.key === picked);
  const at = active ?? (chosen >= 0 ? chosen : last);
  const near = (e: PointerEvent<SVGSVGElement>) =>
    Math.max(0, Math.min(n - 1, Math.round((e.clientX - e.currentTarget.getBoundingClientRect().left - left) / step)));
  const onKey = (e: KeyboardEvent) => {
    if (e.key === "Enter" && onPick && at >= 0) return onPick(points[at].key);
    const d = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    if (!d) return;
    e.preventDefault();
    setActive(Math.max(0, Math.min(n - 1, at + d)));
  };
  // Un segmento per ogni tratto con dati: una lettura mancante interrompe la linea, una isolata resta un punto.
  const lines: string[] = [];
  points.forEach((p, i) => {
    if (p.value === null) return;
    const xy = `${x(i)},${y(p.value)}`;
    if (i === 0 || points[i - 1].value === null) lines.push(`M${xy}L${xy}`);
    else lines[lines.length - 1] += `L${xy}`;
  });
  const every = Math.max(1, Math.ceil(n / Math.max(2, Math.floor(iw / 64))));
  return (
    <div ref={box} className="min-w-0">
      <p className="m-0 min-h-6 text-[14px]" role="status">
        {at >= 0 && (
          <>
            <b className="first-letter:uppercase">{points[at].label}</b>:{" "}
            <span className="tabular">{points[at].value === null ? "–" : format(points[at].value)}</span>
          </>
        )}
      </p>
      {w > 0 && (
        <svg
          className={`grafico ${onPick ? "cursor-pointer" : ""}`}
          height={HEIGHT}
          viewBox={`0 0 ${w} ${HEIGHT}`}
          role="img"
          aria-label={label}
          tabIndex={0}
          onPointerMove={(e) => setActive(near(e))}
          onPointerLeave={() => setActive(null)}
          onBlur={() => setActive(null)}
          onKeyDown={onKey}
          onClick={() => onPick && at >= 0 && onPick(points[at].key)}
        >
          {ticks.map((v) => (
            <g key={v}>
              <line x1={left} x2={w - M.right} y1={y(v)} y2={y(v)} className={v === 0 ? "base" : "griglia"} />
              <text x={left - 8} y={y(v) + 4} textAnchor="end">
                {axis(v)}
              </text>
            </g>
          ))}
          {points.map(
            (p, i) =>
              (n - 1 - i) % every === 0 && (
                <text
                  key={p.key}
                  x={x(i)}
                  y={HEIGHT - 6}
                  textAnchor={n === 1 ? "middle" : i === n - 1 ? "end" : i === 0 ? "start" : "middle"}
                >
                  {p.short}
                </text>
              ),
          )}
          {active !== null && (
            <line x1={x(active)} x2={x(active)} y1={M.top} y2={M.top + ih} stroke="var(--muted)" strokeWidth={1} />
          )}
          {lines.map((d) => (
            <path
              key={d}
              d={d}
              fill="none"
              stroke="var(--accent)"
              strokeWidth={2}
              strokeLinejoin="round"
              strokeLinecap="round"
            />
          ))}
          {at >= 0 && points[at].value !== null && (
            <circle cx={x(at)} cy={y(points[at].value)} r={5} fill="var(--accent)" stroke="var(--bg)" strokeWidth={2} />
          )}
        </svg>
      )}
    </div>
  );
}
