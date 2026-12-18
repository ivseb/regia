// Pezzi comuni delle pagine degli indicatori: stato con colore e testo, valore, formula in parole, andamento.
import { useT } from "../../i18n/react";
import { lookup } from "../../i18n/core";
import { fmtDate, fmtNumber } from "../../i18n/format";
import type { IndStatus, IndUnit, IndValue, Indicator, MeasureRef } from "../../indicatorsApi";
import { RagMark } from "../StatusReports";

type T = ReturnType<typeof useT>;
/** Testo per una chiave composta a runtime: undefined se il catalogo non l'ha. */
const dyn = (key: string, params?: Record<string, string | number>) => lookup(key, params);

/** Stato: il quadratino dei semafori di Regia e il nome scritto accanto (mai solo colore). */
export function StatoIndicatore({ status, size = 10 }: { status: IndStatus; size?: number }) {
  const t = useT();
  const mark =
    status === "nodata" ? (
      <span
        aria-hidden="true"
        className="inline-block shrink-0 border-2 border-dashed border-muted"
        style={{ width: size, height: size }}
      />
    ) : (
      <RagMark value={status === "ok" ? "green" : status === "warn" ? "amber" : "red"} size={size} />
    );
  return (
    <span
      className="inline-flex items-center gap-1.5 whitespace-nowrap"
      data-testid="stato-indicatore"
      data-status={status}
    >
      {mark}
      <span className={status === "ok" ? "" : "font-semibold"}>{t(`indicators.stato.${status}`)}</span>
    </span>
  );
}

export function fmtValue(v: number | null | undefined, unit: IndUnit, t: T): string {
  if (v == null) return "—";
  const n = fmtNumber(v, { maximumFractionDigits: unit === "count" ? 0 : 1 });
  if (unit === "percent") return `${n}%`;
  if (unit === "days") return t("indicators.giorni", { count: Math.round(v), n });
  return n;
}

const asList = (v: unknown): string => (Array.isArray(v) ? v.join(", ") : v == null ? "" : String(v));

/** Una misura con i suoi parametri, in parole. */
export function misuraInParole(ref: MeasureRef, aggregate?: string): string {
  const p = ref.params ?? {};
  const on = (k: string) => p[k] !== undefined && p[k] !== "" && p[k] !== false;
  const gravita = asList(p.gravita ?? p.criticita)
    .split(", ")
    .filter(Boolean)
    .map((g) => dyn(`indicators.gravita.${g}`) ?? g)
    .join(", ");
  const v = {
    query: asList(p.query),
    ruolo: asList(p.con_ruolo),
    tipo: asList(p.review_type) || "…",
    giorni: asList(p.giorni),
    gravita,
  };
  let suffix = "base";
  switch (ref.measure) {
    case "celle_requisiti":
      suffix = on("rilavorate") ? "rilavorate" : p.outcome === "rejected" ? "respinte" : "verificate";
      break;
    case "rilasci_produzione":
      suffix = on("con_incidente") ? "con_incidente" : "base";
      break;
    case "team":
      suffix = on("con_ruolo") ? "con_ruolo" : "base";
      break;
    case "applicazioni":
      suffix = on("con_valutazione") ? "con_valutazione" : "base";
      break;
    case "vulnerabilita_aperte":
      suffix = aggregate === "avg" || aggregate === "max" ? "eta" : "base";
      break;
    case "test_sicurezza_scaduti":
      suffix = on("richiedenti") ? "richiedenti" : "base";
      break;
    case "progetti_fuori_tolleranza":
      suffix = on("tutti") ? "tutti" : "base";
      break;
  }
  return (
    dyn(`indicators.misura.${ref.measure}.${suffix}`, v) ?? dyn(`indicators.cfg.misura.${ref.measure}`) ?? ref.measure
  );
}

/** La formula in parole: «Verifiche respinte su verifiche dei requisiti, trimestre in corso». */
export function formulaInParole(ind: Indicator, t: T): string {
  const per = dyn(`indicators.periodoFrase.${ind.period}`) ?? ind.period;
  const num = misuraInParole(ind.numerator, ind.aggregate);
  if (ind.aggregate === "ratio" && ind.denominator) {
    const den = misuraInParole(ind.denominator);
    return t("indicators.formula.ratio", { num, den: den.charAt(0).toLowerCase() + den.slice(1), per });
  }
  return dyn(`indicators.formula.${ind.aggregate}`, { num, per }) ?? num;
}

/** L'obiettivo in parole, o «Solo andamento» se non ce n'è. */
export function obiettivoInParole(ind: Indicator, t: T): string {
  if (ind.target == null) return t("indicators.soloAndamento");
  return dyn(`indicators.obiettivo.${ind.direction}`, { v: fmtValue(ind.target, ind.unit, t) }) ?? "";
}

/** Perché manca il dato, in una frase (o null se il dato c'è). */
export function motivoSenzaDato(ind: Indicator, t: T): string | null {
  if (ind.unavailable.length > 0) return t("indicators.misuraNonDisponibile");
  if (ind.missing.length > 0) {
    const cosa = Array.from(new Set(ind.missing.map((m) => m.param)))
      .map((k) => dyn(`indicators.completa.${k}`) ?? k)
      .join(", ");
    return t("indicators.daCompletare", { cosa });
  }
  const c = ind.current;
  if (!c) return t("indicators.nonCalcolato");
  if (c.status === "nodata") return dyn(`indicators.nota.${c.note}`) ?? t("indicators.nota.no_data");
  return null;
}

/** Andamento: una linea e i punti, in SVG semplice. L'ultimo punto è pieno; sotto, il testo per chi non vede. */
export function Andamento({ values, unit, target }: { values: IndValue[]; unit: IndUnit; target: number | null }) {
  const t = useT();
  const pts = values.filter((v) => v.value != null);
  const w = 160;
  const h = 44;
  if (values.length < 2 || pts.length < 2) {
    return <p className="m-0 text-[12px] text-muted">{t("indicators.andamentoVuoto")}</p>;
  }
  const nums = pts.map((v) => v.value as number);
  let lo = Math.min(...nums, target ?? Infinity);
  let hi = Math.max(...nums, target ?? -Infinity);
  if (lo === hi) {
    lo -= 1;
    hi += 1;
  }
  const x = (i: number) => 4 + (i * (w - 8)) / (values.length - 1);
  const y = (v: number) => h - 4 - ((v - lo) * (h - 8)) / (hi - lo);
  const line = values
    .map((v, i) => (v.value == null ? null : `${x(i).toFixed(1)},${y(v.value).toFixed(1)}`))
    .filter(Boolean)
    .join(" ");
  const last = values.length - 1;
  const first = pts[0];
  const end = pts[pts.length - 1];
  return (
    <figure className="m-0" data-testid="andamento">
      <svg
        viewBox={`0 0 ${w} ${h}`}
        width="100%"
        height={h}
        role="img"
        aria-label={t("indicators.andamentoAria", {
          n: values.length,
          da: fmtValue(first.value, unit, t),
          a: fmtValue(end.value, unit, t),
        })}
        className="max-w-[200px] overflow-visible"
      >
        {target != null && (
          <line
            x1="0"
            x2={w}
            y1={y(target)}
            y2={y(target)}
            stroke="currentColor"
            strokeDasharray="3 3"
            className="text-muted"
            strokeWidth="1"
          />
        )}
        <polyline points={line} fill="none" stroke="currentColor" strokeWidth="1.5" className="text-accent" />
        {values.map((v, i) =>
          v.value == null ? null : (
            <circle
              key={v.period_start}
              cx={x(i)}
              cy={y(v.value)}
              r={i === last ? 3 : 2}
              className={i === last ? "fill-current text-accent" : "fill-bg text-accent"}
              stroke="currentColor"
              strokeWidth="1.5"
            />
          ),
        )}
      </svg>
      <figcaption className="text-[11px] text-muted">
        {t("indicators.andamento", { count: values.length })} · {fmtDate(values[0].period_start)} –{" "}
        {fmtDate(values[last].period_start)}
      </figcaption>
    </figure>
  );
}
