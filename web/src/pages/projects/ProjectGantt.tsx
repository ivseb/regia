import { useEffect, useEffectEvent, useMemo, useRef, useState } from "react";
import { type PlanItem, type ProjectPlan, propose } from "../../api/projectsApi";
import { useT } from "../../i18n/react";
import { Markers, NonWorkdays, PX_PER_DAY, TimeHeader, type Zoom } from "../../components/timeline";
import {
  H,
  criticalPath,
  envelope,
  itemsByPhase,
  proposedDuration,
  rowHeight,
  type Row,
  type Span,
} from "./plan-logic";
import * as cal from "../../lib/calendar";
import type { Run } from "./PhaseControls";
import { EmptyPlan } from "./EmptyPlan";
import { usePlanDrag } from "./usePlanDrag";
import { LabelCell } from "./GanttLabels";
import type { Adding } from "./GanttForms";
import { PhaseBar, Bar, BaselineMark } from "./GanttBars";
import { Arrows } from "./GanttArrows";

const LABEL = 320;

export function Gantt({
  plan,
  refKey,
  zoom,
  canEdit,
  busy,
  run,
  showBaseline,
}: {
  plan: ProjectPlan;
  refKey: string;
  zoom: Zoom;
  canEdit: boolean;
  busy: boolean;
  run: Run;
  showBaseline: boolean;
}) {
  const t = useT();
  const px = PX_PER_DAY[zoom];
  const [adding, setAdding] = useState<Adding | null>(null);
  const [involving, setInvolving] = useState<string | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const [vw, setVw] = useState(640);

  useEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const on = () => setVw(el.clientWidth);
    on();
    const ro = new ResizeObserver(on);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const items = plan.items;
  const base = useMemo(() => {
    const m = new Map<string, Span>();
    for (const i of items) if (i.start) m.set(i.id, { s: cal.parse(i.start), e: cal.parse(i.end ?? i.start) });
    return m;
  }, [items]);

  // Voci senza date: barra tratteggiata da oggi, durata dalla stima.
  const ghost = useMemo(() => {
    const m = new Map<string, Span>();
    const s = cal.nextWorkday(cal.today());
    for (const i of items)
      if (!i.start && i.state_category !== "cancelled") m.set(i.id, { s, e: cal.endAfter(s, proposedDuration(i)) });
    return m;
  }, [items]);

  const { spans, draggingId, onDown, onMove, onUp, onCancel } = usePlanDrag({ items, base, px, canEdit, busy, run });
  const crit = useMemo(() => criticalPath(items, spans), [items, spans]);

  // Righe e posizioni verticali.
  const rows = useMemo(
    () => itemsByPhase(plan.phases, items, spans, ghost, canEdit),
    [plan.phases, items, spans, ghost, canEdit],
  );
  const { tops, yOf, height, phaseItems } = useMemo(() => {
    const tops: number[] = [];
    const yOf = new Map<string, number>();
    const phaseItems = new Map<string, PlanItem[]>();
    let y = 0;
    let cur = "none";
    for (const r of rows) {
      tops.push(y);
      const h = rowHeight(r);
      if (r.k === "phase") cur = r.id;
      if (r.k === "item") {
        yOf.set(r.it.id, y + h / 2);
        const group = phaseItems.get(cur);
        if (group) group.push(r.it);
        else phaseItems.set(cur, [r.it]);
      }
      y += h;
    }
    return { tops, yOf, height: y, phaseItems };
  }, [rows]);

  // Intervallo visibile: dal lunedì prima dell'inizio (o di oggi) a qualche settimana dopo fine e scadenza.
  const { from, days } = useMemo(() => {
    const pts = [cal.today()];
    for (const s of base.values()) pts.push(s.s, s.e);
    for (const s of ghost.values()) pts.push(s.e);
    if (showBaseline)
      for (const i of items) for (const d of [i.baseline_start, i.baseline_end]) if (d) pts.push(cal.parse(d));
    if (plan.project.target) pts.push(cal.parse(plan.project.target));
    const f = cal.monday(cal.addDays(Math.min(...pts), -7));
    const to = cal.addDays(Math.max(...pts), zoom === "mesi" ? 60 : 28);
    return { from: f, days: cal.diffDays(f, to) };
  }, [base, ghost, plan.project.target, zoom, showBaseline, items]);
  const width = days * px;
  const xOf = (d: number) => cal.diffDays(from, d) * px;
  // Ricentrare il piano a ogni cambio di data farebbe perdere di vista la barra appena spostata.
  const scrollToStart = useEffectEvent(() => {
    const firstStart = base.size > 0 ? Math.min(...[...base.values()].map((s) => s.s)) : cal.today();
    const el = scroller.current;
    if (el) el.scrollLeft = Math.max(0, cal.diffDays(from, firstStart) * px - 3 * px - 8);
  });
  useEffect(() => {
    scrollToStart();
  }, [zoom, plan.project.id]);

  const markers = plan.project.target
    ? [
        {
          at: plan.project.target,
          label:
            plan.project.target_kind === "project"
              ? t("projects.scadenza.marker")
              : plan.project.target_kind === "regulatory"
                ? t("projects.piano.markerRegulatory")
                : t("projects.piano.markerDesired"),
          tone: plan.project.target_kind === "desired" ? ("muted" as const) : ("flag" as const),
        },
      ]
    : [];

  function involve(it: PlanItem) {
    if (it.team_id || it.assignee_id || it.supplier_id) run(() => propose(it.id));
    else setInvolving(it.id);
  }

  if (items.length === 0 && plan.phases.length === 0 && !canEdit) return <EmptyPlan canEdit={false} />;

  return (
    <>
      <p className="m-0 text-[12.5px] text-muted">
        {canEdit ? t("projects.piano.helpEdit") : t("projects.piano.helpReadOnly")} {t("projects.piano.helpCritical")}
        {showBaseline && plan.baseline && ` ${t("projects.baseline.help", { number: plan.baseline.number })}`}
      </p>
      <div ref={scroller} className="overflow-x-auto border border-hair" style={{ touchAction: "pan-x pan-y" }}>
        <div style={{ width: LABEL + width }}>
          <TimeHeader from={from} days={days} px={px} zoom={zoom} label={LABEL} />
          <div className="relative flex">
            <div className="sticky left-0 z-20 shrink-0 border-r border-hair bg-bg" style={{ width: LABEL }}>
              {rows.map((r, i) => (
                <LabelCell
                  key={rowKey(r, i)}
                  row={r}
                  plan={plan}
                  canEdit={canEdit}
                  busy={busy}
                  vw={vw}
                  adding={adding}
                  setAdding={setAdding}
                  involving={involving}
                  setInvolving={setInvolving}
                  involve={involve}
                  refKey={refKey}
                  run={run}
                />
              ))}
            </div>
            <div className="relative" style={{ width, height }}>
              <NonWorkdays from={from} days={days} px={px} height={height} />
              {rows.map((r, i) => (
                <div
                  key={rowKey(r, i)}
                  className={`absolute left-0 border-b border-hair/60 ${r.k === "phase" ? "bg-hair/25" : ""}`}
                  style={{ top: tops[i], height: rowHeight(r), width }}
                />
              ))}
              <Markers from={from} px={px} height={height} markers={markers} />
              {showBaseline &&
                rows.map((r) =>
                  r.k === "item" && r.it.in_baseline ? (
                    <BaselineMark
                      key={"b" + r.it.id}
                      it={r.it}
                      y={yOf.get(r.it.id)!}
                      depth={r.depth}
                      xOf={xOf}
                      px={px}
                    />
                  ) : null,
                )}
              <Arrows
                items={items}
                spans={spans}
                yOf={yOf}
                xOf={xOf}
                px={px}
                width={width}
                height={height}
                crit={crit}
              />
              {rows.map((r, i) => {
                if (r.k === "phase")
                  return (
                    <PhaseBar
                      key={rowKey(r, i)}
                      phase={r.phase}
                      y={tops[i] + H.phase / 2}
                      span={envelope(phaseItems.get(r.id) ?? [], spans)}
                      xOf={xOf}
                      px={px}
                    />
                  );
                if (r.k !== "item") return null;
                const it = r.it;
                const real = spans.get(it.id);
                const span = real ?? ghost.get(it.id);
                if (!span) return null;
                return (
                  <Bar
                    key={it.id}
                    it={it}
                    span={span}
                    isGhost={!real}
                    y={yOf.get(it.id)!}
                    x={xOf(span.s)}
                    px={px}
                    depth={r.depth}
                    crit={crit.has(it.id)}
                    dragging={draggingId === it.id}
                    canEdit={canEdit}
                    onDown={onDown}
                    onMove={onMove}
                    onUp={onUp}
                    onCancel={onCancel}
                  />
                );
              })}
            </div>
          </div>
        </div>
      </div>
    </>
  );
}

function rowKey(r: Row, i: number): string {
  if (r.k === "phase") return "p" + r.id;
  if (r.k === "item") return r.it.id;
  if (r.k === "add") return "a" + r.id;
  return "aa" + r.wp.id + i;
}
