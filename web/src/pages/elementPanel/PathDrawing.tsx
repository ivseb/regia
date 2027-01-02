// Il disegno del percorso: le fasi in fila con il «+» in mezzo, i ritorni sotto e ciò che accade
// negli altri elementi. Le fasi fuori dal percorso stanno in una riga a parte.
import { arcsOf } from "./arcs";
import { Fragment, useEffect, useMemo, useRef, useState } from "react";
import { useT } from "../../i18n/react";
import { baseFields, linkSentence, type Panel } from "./context";
import { insertAfter, linkFrom, linkTo, mainPath, offPath, phaseCounts, returns, same } from "./model";
import { lives } from "./RuleList";
import { needsOf, startCounts, startsIn, stepIndex } from "./steps";

/** Oltre questo numero di ritorni il disegno parte senza: si accendono con la casella. */
const MANY_RETURNS = 4;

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
  // Nel riquadro sta ciò che succede stando lì; ciò che serve per arrivarci sta sulla freccia.
  const summary = (name: string, i: number) => {
    const { reviews, others } = startCounts(startsIn(d, name).filter((r) => lives(p, r)));
    const days = d.phases.find((x) => same(x.name, name))?.max_days;
    const data = i ? 0 : phaseCounts(p.s, base, name).data;
    return [
      reviews ? t("elementPanel.count.reviews", { count: reviews }) : "",
      others ? t("elementPanel.count.alone", { count: others }) : "",
      data ? t("elementPanel.count.data", { count: data }) : "",
      days ? t("elementPanel.count.days", { count: days }) : "",
    ].filter(Boolean);
  };
  const needed = (from: string, to: string) => {
    const at = stepIndex(d, from, to);
    if (at < 0) return t("elementPanel.step.missingShort");
    const waits = links.filter((l) => l.kind === "wait" && l.from === p.typeKey && same(linkFrom(l), to)).length;
    const n =
      needsOf(p.s, p.base, from, to).filter((x) => x.mode !== "off").length +
      waits +
      (d.transitions[at].approval ? 1 : 0);
    if (n) return t("elementPanel.step.needs", { count: n });
    return t(d.transitions[at].system ? "elementPanel.step.aloneShort" : "elementPanel.step.freeShort");
  };
  const arrowOn = (from: string, to: string) => same(p.phase, to) && p.from !== "" && same(p.from, from);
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
  }, [p.phase, p.from]);
  const on = (name: string) => !p.from && same(p.phase, name);
  const box = (name: string, i: number) => (
    <button
      type="button"
      onClick={() => p.pick(name)}
      aria-pressed={on(name)}
      data-testid="fase"
      className={`flex h-full min-h-[76px] w-full min-w-[132px] flex-col justify-center gap-0.5 border-2 px-2.5 py-2 text-left ${on(name) ? "border-accent bg-sel" : "border-hair bg-bg hover:border-accent"}`}
    >
      <span className="text-[14px] leading-tight font-semibold [overflow-wrap:anywhere] hyphens-auto">{name}</span>
      <span className="text-[12px] leading-snug text-muted">{summary(name, i).join(", ")}</span>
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
            gridTemplateColumns: `repeat(${Math.max(0, main.length - 1)}, minmax(132px, 1.6fr) minmax(92px, .8fr)) minmax(132px, 1.6fr)`,
          }}
        >
          {main.map((ph, i) => (
            <Fragment key={ph.name}>
              <div style={{ gridColumn: 2 * i + 1, gridRow: 1 }}>{box(ph.name, i)}</div>
              {i > 0 && (
                <div style={{ gridColumn: 2 * i, gridRow: 1 }} className="flex flex-col items-stretch justify-center">
                  {p.canPath && (
                    <button
                      type="button"
                      className="mx-auto flex h-6 w-11 flex-none items-center justify-center border-0 bg-transparent"
                      aria-label={t("elementPanel.addBetween", { a: main[i - 1].name, b: ph.name })}
                      title={t("elementPanel.addBetween", { a: main[i - 1].name, b: ph.name })}
                      onClick={() => add(main[i - 1].name)}
                    >
                      <span
                        aria-hidden="true"
                        className="flex size-[20px] items-center justify-center rounded-full border border-hair bg-bg text-[14px] leading-none text-muted hover:border-accent hover:text-accent"
                      >
                        +
                      </span>
                    </button>
                  )}
                  <Arrow
                    label={t("elementPanel.step.aria", {
                      from: main[i - 1].name,
                      to: ph.name,
                      needs: needed(main[i - 1].name, ph.name),
                    })}
                    text={needed(main[i - 1].name, ph.name)}
                    on={arrowOn(main[i - 1].name, ph.name)}
                    dashed={stepIndex(d, main[i - 1].name, ph.name) < 0}
                    onClick={() => p.pick(ph.name, main[i - 1].name)}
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
              <button
                type="button"
                data-testid="ritorno"
                aria-pressed={arrowOn(main[a.from].name, main[a.to].name)}
                onClick={() => p.pick(main[a.to].name, main[a.from].name)}
                className={`absolute -bottom-3 left-1/2 min-h-6 max-w-full -translate-x-1/2 truncate border-0 px-2 text-[12px] leading-5 hover:text-accent ${arrowOn(main[a.from].name, main[a.to].name) ? "bg-sel font-semibold text-fg" : "bg-bg text-muted"}`}
              >
                {a.label || t("elementPanel.returnTo", { phase: main[a.to].name })}
              </button>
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
              aria-pressed={on(ph.name)}
              data-testid="fase"
              className={`min-h-11 border px-3 py-1.5 text-[13px] font-semibold ${on(ph.name) ? "border-accent bg-sel" : "border-hair hover:border-accent"}`}
            >
              {ph.name}
            </button>
          ))}
        </div>
      )}
    </section>
  );
}

/** La freccia tra due fasi: dice quante cose servono per passare e si clicca per vederle. */
function Arrow({
  label,
  text,
  on,
  dashed,
  onClick,
}: {
  label: string;
  text: string;
  on: boolean;
  dashed: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      data-testid="freccia"
      aria-label={label}
      aria-pressed={on}
      onClick={onClick}
      className={`flex min-h-11 w-full flex-col justify-center gap-1 border-0 px-0 text-center ${on ? "bg-sel text-fg" : "bg-transparent text-muted hover:text-accent"}`}
    >
      <span className={`px-1 text-[12px] leading-tight ${on ? "font-semibold" : ""}`}>{text}</span>
      <span aria-hidden="true" className="flex w-full items-center">
        <span className={`flex-1 border-t-2 border-current ${dashed ? "border-dashed" : ""}`} />
        <span className="size-0 border-y-[5px] border-l-[7px] border-y-transparent border-l-current" />
      </span>
    </button>
  );
}
