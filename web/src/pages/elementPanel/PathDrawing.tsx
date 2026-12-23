// Il disegno del percorso: le fasi in fila con il «+» in mezzo, i ritorni sotto e ciò che accade
// negli altri elementi. Le fasi fuori dal percorso stanno in una riga a parte.
import { Fragment, useEffect, useMemo, useRef, useState } from "react";
import { useT } from "../../i18n/react";
import { baseFields, linkSentence, type Panel } from "./context";
import {
  entries,
  forwardIndex,
  insertAfter,
  linkFrom,
  linkTo,
  mainPath,
  offPath,
  requiredFrom,
  returns,
  rulesIn,
  same,
} from "./model";

/** Oltre questo numero di ritorni il disegno parte senza: si accendono con la casella. */
const MANY_RETURNS = 4;

type Arc = { from: number; to: number; label: string; row: number };

/** Dispone i ritorni su più righe, così due che si sovrappongono non si coprono. */
function arcsOf(items: { from: number; to: number; label: string }[]): { arcs: Arc[]; rows: number } {
  const rows: [number, number][][] = [];
  const arcs = [...items]
    .sort((a, b) => a.from - a.to - (b.from - b.to))
    .map((a) => {
      let row = rows.findIndex((r) => r.every(([x, y]) => a.from <= x || a.to >= y));
      if (row < 0) row = rows.push([]) - 1;
      rows[row].push([a.to, a.from]);
      return { ...a, row };
    });
  return { arcs, rows: rows.length };
}

export function PathDrawing({ p, onAdded }: { p: Panel; onAdded: () => void }) {
  const t = useT();
  const d = p.s.def;
  const main = mainPath(d);
  const back = useMemo(() => returns(d), [d]);
  const [showBack, setShowBack] = useState(back.length <= MANY_RETURNS);
  const { arcs, rows } = arcsOf(showBack ? back : []);
  const base = useMemo(() => baseFields(p.meta, p.locks, p.s.def), [p.meta, p.locks, p.s.def]);
  const links = p.s.links.filter((l) => l.enabled && (l.from === p.typeKey || l.to === p.typeKey));
  const linksAt = (name: string) =>
    links.filter(
      (l) => (l.from === p.typeKey && same(linkFrom(l), name)) || (l.to === p.typeKey && same(linkTo(l), name)),
    );
  const summary = (name: string) => {
    const data =
      p.s.fields.filter((f) => same(f.from, name)).length +
      base.filter((b) => b.requirable && same(requiredFrom(d, b.key), name)).length;
    const gates = entries(d, name)
      .slice(0, 1)
      .flatMap((i) => d.transitions[i].gates ?? []).length;
    const rules = rulesIn(d, name).length;
    return [
      data ? t("elementPanel.count.data", { count: data }) : "",
      gates ? t("elementPanel.count.checks", { count: gates }) : "",
      rules ? t("elementPanel.count.rules", { count: rules }) : "",
    ].filter(Boolean);
  };
  const add = (after: string) => {
    let name = "";
    p.edit((s) => {
      name = insertAfter(s, after, t("elementPanel.newPhase"));
    });
    p.pick(name);
    onAdded();
  };
  // Su uno schermo stretto la fase scelta può restare fuori dal riquadro: si porta in vista solo lui, non la pagina.
  const strip = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = strip.current?.querySelector<HTMLElement>("[aria-pressed=true]");
    if (!strip.current || !el) return;
    const view = strip.current.getBoundingClientRect();
    const box = el.getBoundingClientRect();
    if (box.left < view.left || box.right > view.right)
      strip.current.scrollLeft += box.left - view.left - (view.width - box.width) / 2;
  }, [p.phase]);
  const box = (name: string) => (
    <button
      type="button"
      onClick={() => p.pick(name)}
      aria-pressed={same(p.phase, name)}
      data-testid="fase"
      className={`flex h-full min-h-[76px] w-full min-w-[132px] flex-col justify-center gap-0.5 border-2 px-2.5 py-2 text-left ${same(p.phase, name) ? "border-accent bg-sel" : "border-hair bg-bg hover:border-accent"}`}
    >
      <span className="text-[14px] leading-tight font-semibold [overflow-wrap:anywhere] hyphens-auto">{name}</span>
      <span className="text-[12px] leading-snug text-muted">{summary(name).join(", ")}</span>
    </button>
  );
  return (
    <section aria-label={t("elementPanel.drawing")} className="flex min-w-0 flex-col gap-2 border border-hair p-3">
      <div className="flex flex-wrap items-center gap-x-5">
        <p className="m-0 flex-[1_1_260px] text-muted">
          {t(p.canPath ? "elementPanel.drawingHelp" : "elementPanel.drawingHelpRead")}
        </p>
        {back.length > 0 && (
          <label className="flex min-h-11 cursor-pointer items-center gap-2">
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              checked={showBack}
              onChange={(e) => setShowBack(e.target.checked)}
            />
            <span>{t("elementPanel.showReturns")}</span>
          </label>
        )}
      </div>
      <div ref={strip} className="overflow-x-auto px-0.5 pt-1 pb-2">
        <div
          className="grid"
          style={{
            gridTemplateColumns: `repeat(${Math.max(0, main.length - 1)}, minmax(132px, 1.6fr) minmax(44px, .5fr)) minmax(132px, 1.6fr)`,
          }}
        >
          {main.map((ph, i) => (
            <Fragment key={ph.name}>
              <div style={{ gridColumn: 2 * i + 1, gridRow: 1 }}>{box(ph.name)}</div>
              {i > 0 && (
                <div style={{ gridColumn: 2 * i, gridRow: 1 }} className="flex items-center">
                  <span
                    aria-hidden="true"
                    className={`flex-1 border-t-2 border-muted ${forwardIndex(d, main[i - 1].name, ph.name) < 0 ? "border-dashed" : ""}`}
                  />
                  {p.canPath && (
                    <button
                      type="button"
                      className="-mx-2.5 flex size-11 flex-none items-center justify-center border-0 bg-transparent"
                      aria-label={t("elementPanel.addBetween", { a: main[i - 1].name, b: ph.name })}
                      title={t("elementPanel.addBetween", { a: main[i - 1].name, b: ph.name })}
                      onClick={() => add(main[i - 1].name)}
                    >
                      <span
                        aria-hidden="true"
                        className="flex size-[22px] items-center justify-center rounded-full border border-accent bg-bg text-[15px] leading-none text-accent"
                      >
                        +
                      </span>
                    </button>
                  )}
                  <span aria-hidden="true" className="flex-1 border-t-2 border-muted" />
                  <span
                    aria-hidden="true"
                    className="size-0 border-y-[5px] border-l-[7px] border-y-transparent border-l-muted"
                  />
                </div>
              )}
            </Fragment>
          ))}
          {arcs.map((a) => (
            <div
              key={`${a.from}>${a.to}`}
              className="relative mx-6 mb-3 border-2 border-t-0 border-dashed border-muted"
              style={{
                gridColumn: `${2 * a.to + 1} / ${2 * a.from + 2}`,
                gridRow: `2 / span ${a.row + 1}`,
                height: 24 + 34 * a.row,
              }}
            >
              <span
                aria-hidden="true"
                className="absolute top-0 -left-[7px] size-0 border-x-[6px] border-b-[8px] border-x-transparent border-b-muted"
              />
              <span className="absolute -bottom-2.5 left-1/2 max-w-full -translate-x-1/2 truncate bg-bg px-2 text-[12px] leading-5 text-muted">
                {a.label || t("elementPanel.returnTo", { phase: main[a.to].name })}
              </span>
            </div>
          ))}
          {main.map((ph, i) => {
            const here = linksAt(ph.name);
            if (!here.length) return null;
            return (
              <div
                key={ph.name}
                className="flex flex-col gap-1.5 pt-2"
                style={{ gridColumn: 2 * i + 1, gridRow: 2 + rows }}
              >
                {here.map((l) => {
                  const out = l.from === p.typeKey;
                  const other = out ? l.to : l.from;
                  return (
                    <button
                      key={l.key}
                      type="button"
                      className="min-h-11 border-0 border-l-[3px] border-accent bg-sel px-2 py-1 text-left text-[12px] leading-snug"
                      title={linkSentence(p, l)}
                      onClick={() => p.goType(other, out ? linkTo(l) : linkFrom(l))}
                    >
                      {t(`elementPanel.lane.${l.kind}.${out ? "out" : "in"}`, { name: p.typeName(other) })} →
                    </button>
                  );
                })}
              </div>
            );
          })}
        </div>
      </div>
      {offPath(d).length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-[13px] text-muted">{t("elementPanel.offPath")}</span>
          {offPath(d).map((ph) => (
            <button
              key={ph.name}
              type="button"
              onClick={() => p.pick(ph.name)}
              aria-pressed={same(p.phase, ph.name)}
              data-testid="fase"
              className={`min-h-11 border px-3 py-1.5 text-[13px] font-semibold ${same(p.phase, ph.name) ? "border-accent bg-sel" : "border-hair hover:border-accent"}`}
            >
              {ph.name}
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
