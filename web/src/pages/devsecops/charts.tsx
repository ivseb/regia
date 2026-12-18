// I grafici del cruscotto, in SVG senza librerie: la linea nel tempo con il valore sotto il puntatore, la barra
// critiche/alte, la linea piccola delle righe e le colonne. Ogni grafico ha accanto i suoi numeri scritti: il
// colore non è mai l'unico modo di leggerlo.
import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from "react";
import { tr } from "../../i18n/core";
import { fmtDate, fmtNumber } from "../../i18n/format";
import { tetto, type Coppia } from "../../dashboard";

export const CRITICA = "var(--g-critica)";
export const ALTA = "var(--g-alta)";

const giornoBreve = (iso: string) => fmtDate(iso, { day: "numeric", month: "short" });

function useLarghezza() {
  const ref = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(0);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const o = new ResizeObserver(([e]) => setW(Math.round(e.contentRect.width)));
    o.observe(el);
    return () => o.disconnect();
  }, []);
  return [ref, w] as const;
}

const M = { top: 10, right: 12, bottom: 24, left: 44 };

/** La cornice comune: assi, griglia, il punto scelto col puntatore o con le frecce, e il suo riquadro. */
function Cornice({
  points,
  max,
  height,
  label,
  testid,
  dettaglio,
  children,
}: {
  points: string[];
  max: number;
  height: number;
  label: string;
  testid?: string;
  dettaglio: (i: number) => ReactNode;
  children: (g: {
    x: (i: number) => number;
    y: (v: number) => number;
    passo: number;
    attivo: number | null;
  }) => ReactNode;
}) {
  const [ref, w] = useLarghezza();
  const [attivo, setAttivo] = useState<number | null>(null);
  const n = points.length;
  const iw = Math.max(1, w - M.left - M.right);
  const ih = height - M.top - M.bottom;
  const passo = n > 1 ? iw / (n - 1) : iw;
  const x = (i: number) => M.left + i * passo;
  const y = (v: number) => M.top + ih - (v / max) * ih;
  const muovi = (e: PointerEvent<SVGSVGElement>) => {
    const r = e.currentTarget.getBoundingClientRect();
    setAttivo(Math.max(0, Math.min(n - 1, Math.round((e.clientX - r.left - M.left) / passo))));
  };
  const tasto = (e: KeyboardEvent) => {
    const d = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    if (!d) return;
    e.preventDefault();
    setAttivo((a) => Math.max(0, Math.min(n - 1, (a ?? n - 1) + d)));
  };
  const etichette = w < 420 ? [0, n - 1] : [0, Math.round((n - 1) / 3), Math.round(((n - 1) * 2) / 3), n - 1];
  const left = attivo === null ? 0 : x(attivo);
  return (
    <div ref={ref} className="relative min-w-0" data-testid={testid}>
      {w > 0 && (
        <svg
          className="grafico"
          height={height}
          viewBox={`0 0 ${w} ${height}`}
          role="img"
          aria-label={label}
          tabIndex={0}
          onPointerMove={muovi}
          onPointerDown={muovi}
          onPointerLeave={() => setAttivo(null)}
          onKeyDown={tasto}
          onBlur={() => setAttivo(null)}
        >
          {[0, max / 2, max].map((v) => (
            <g key={v}>
              <line x1={M.left} x2={w - M.right} y1={y(v)} y2={y(v)} className={v === 0 ? "base" : "griglia"} />
              <text x={M.left - 8} y={y(v) + 4} textAnchor="end">
                {fmtNumber(v)}
              </text>
            </g>
          ))}
          {etichette.map((i) => (
            <text key={i} x={x(i)} y={height - 6} textAnchor={i === 0 ? "start" : i === n - 1 ? "end" : "middle"}>
              {i === n - 1 ? tr("pannelli.oggi") : giornoBreve(points[i])}
            </text>
          ))}
          {attivo !== null && (
            <line x1={x(attivo)} x2={x(attivo)} y1={M.top} y2={M.top + ih} stroke="var(--muted)" strokeWidth={1} />
          )}
          {children({ x, y, passo, attivo })}
        </svg>
      )}
      {attivo !== null && w > 0 && (
        <div
          role="status"
          className="pointer-events-none absolute top-0 z-10 border border-rule bg-bg px-2.5 py-1.5 text-[13px] whitespace-nowrap"
          style={left > w / 2 ? { right: w - left + 10 } : { left: left + 10 }}
        >
          <b className="block">{giornoBreve(points[attivo])}</b>
          {dettaglio(attivo)}
        </div>
      )}
    </div>
  );
}

/** Una misura nel tempo. I tratti senza dati restano vuoti: non sono zero. */
export function Linea({
  points,
  values,
  color,
  label,
  dettaglio,
  testid,
}: {
  points: string[];
  values: (number | null)[];
  color: string;
  label: string;
  dettaglio: (i: number) => ReactNode;
  testid?: string;
}) {
  const max = tetto(Math.max(0, ...values.map((v) => v ?? 0)));
  return (
    <Cornice points={points} max={max} height={190} label={label} dettaglio={dettaglio} testid={testid}>
      {({ x, y, attivo }) => {
        const tratti: [number, number][][] = [];
        values.forEach((v, i) => {
          if (v === null) return;
          if (i === 0 || values[i - 1] === null) tratti.push([]);
          tratti[tratti.length - 1].push([x(i), y(v)]);
        });
        const ultimo = values.reduce<number>((a, v, i) => (v === null ? a : i), -1);
        const punto = attivo !== null && values[attivo] !== null ? attivo : ultimo;
        return (
          <>
            {tratti.map((t, i) => {
              const d = t.map(([a, b], j) => `${j ? "L" : "M"}${a},${b}`).join("");
              return (
                <g key={i}>
                  {t.length > 1 && (
                    <path d={`${d}L${t[t.length - 1][0]},${y(0)}L${t[0][0]},${y(0)}Z`} fill={color} opacity={0.12} />
                  )}
                  <path d={d} fill="none" stroke={color} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
                </g>
              );
            })}
            {punto >= 0 && (
              <circle
                cx={x(punto)}
                cy={y(values[punto] ?? 0)}
                r={4.5}
                fill={color}
                stroke="var(--bg)"
                strokeWidth={2}
              />
            )}
          </>
        );
      }}
    </Cornice>
  );
}

/** Quanti, intervallo per intervallo. */
export function Colonne({
  points,
  values,
  label,
  dettaglio,
  testid,
}: {
  points: string[];
  values: number[];
  label: string;
  dettaglio: (i: number) => ReactNode;
  testid?: string;
}) {
  return (
    <Cornice
      points={points}
      max={tetto(Math.max(0, ...values))}
      height={170}
      label={label}
      dettaglio={dettaglio}
      testid={testid}
    >
      {({ x, y, passo, attivo }) => {
        const w = Math.max(2, Math.min(24, passo - 3));
        return values.map(
          (v, i) =>
            v > 0 && (
              <rect
                key={i}
                x={Math.min(x(i) - w / 2, x(values.length - 1) - w)}
                y={y(v)}
                width={w}
                height={y(0) - y(v)}
                fill="var(--g-barre)"
                opacity={attivo === null || attivo === i ? 1 : 0.5}
              />
            ),
        );
      }}
    </Cornice>
  );
}

/** Critiche e alte in una barra, sulla stessa scala delle altre righe. Il segno verticale è il totale al rilascio. */
export function BarraGravi({ v, max, prima }: { v: Coppia; max: number; prima?: Coppia | null }) {
  const pct = (n: number) => `${max > 0 ? (n / max) * 100 : 0}%`;
  return (
    <span aria-hidden="true" className="relative my-1 flex h-2.5 w-full max-w-[260px] gap-[2px]">
      {v.critical > 0 && (
        <span className="h-full min-w-[3px]" style={{ width: pct(v.critical), background: CRITICA }} />
      )}
      {v.high > 0 && <span className="h-full min-w-[3px]" style={{ width: pct(v.high), background: ALTA }} />}
      {v.critical + v.high === 0 && <span className="h-full w-[3px] bg-ok" />}
      {prima && prima.critical + prima.high > 0 && (
        <span
          className="absolute -top-1 h-[18px] w-[2px] bg-fg"
          style={{ left: `min(${pct(prima.critical + prima.high)}, 100% - 2px)` }}
        />
      )}
    </span>
  );
}

/** L'andamento di una riga, senza assi: i numeri stanno accanto. */
export function Lineetta({ series, label }: { series: ([number, number] | null)[]; label: string }) {
  const tot = series.map((s) => (s ? s[0] + s[1] : null));
  if (tot.filter((v) => v !== null).length < 2)
    return <span className="text-[13px] text-muted">{tr("pannelli.cru.storia_corta")}</span>;
  const W = 120;
  const H = 28;
  const max = Math.max(1, ...tot.map((v) => v ?? 0));
  const p = tot.map((v, i) =>
    v === null ? null : ([(i / (tot.length - 1)) * (W - 6) + 2, H - 3 - (v / max) * (H - 7)] as const),
  );
  const ultimo = p.filter((q) => q !== null).pop();
  return (
    <svg width={W} height={H} role="img" aria-label={label} className="block">
      <path
        d={p.map((q, i) => (q ? `${i && p[i - 1] ? "L" : "M"}${q[0]},${q[1]}` : "")).join("")}
        fill="none"
        stroke="var(--g-barre)"
        strokeWidth={2}
        strokeLinejoin="round"
        strokeLinecap="round"
      />
      {ultimo && <circle cx={ultimo[0]} cy={ultimo[1]} r={3} fill="var(--fg)" />}
    </svg>
  );
}

export function Legenda({ rilascio }: { rilascio?: boolean }) {
  return (
    <span className="inline-flex flex-wrap items-center gap-x-4 gap-y-1 text-[13px] text-muted">
      <span className="inline-flex items-center gap-1.5">
        <span aria-hidden="true" className="inline-block size-2.5" style={{ background: CRITICA }} />
        {tr("pannelli.cru.critiche")}
      </span>
      <span className="inline-flex items-center gap-1.5">
        <span aria-hidden="true" className="inline-block size-2.5" style={{ background: ALTA }} />
        {tr("pannelli.cru.alte")}
      </span>
      {rilascio && (
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden="true" className="inline-block h-3.5 w-[2px] bg-fg" />
          {tr("pannelli.cru.legenda_rilascio")}
        </span>
      )}
    </span>
  );
}
