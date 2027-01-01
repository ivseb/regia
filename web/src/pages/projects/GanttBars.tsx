import { type PointerEvent as RPointerEvent } from "react";
import { useNavigate } from "@tanstack/react-router";
import type { Phase, PlanItem } from "../../api/projectsApi";
import { useT } from "../../i18n/react";
import { useConflictText } from "./shared";
import type { Span } from "./plan-logic";
import * as cal from "../../lib/calendar";

export function PhaseBar({
  phase,
  y,
  span,
  xOf,
  px,
}: {
  phase: Phase | null;
  y: number;
  span: Span | null;
  xOf: (d: number) => number;
  px: number;
}) {
  const t = useT();
  if (!span) return null;
  const x = xOf(span.s);
  const w = (cal.diffDays(span.s, span.e) + 1) * px;
  const pct = phase ? Math.min(100, Math.max(0, phase.progress)) : 0;
  return (
    <div
      className="pointer-events-none absolute z-10"
      style={{ left: x, width: Math.max(w, 6), top: y - 5, height: 10 }}
      title={t("projects.piano.phaseTitle", {
        name: phase?.name ?? t("projects.piano.noPhase"),
        from: cal.shortYear(span.s),
        to: cal.shortYear(span.e),
      })}
    >
      <div className="h-full border border-fg bg-bg">
        <div className="h-full bg-fg" style={{ width: `${pct}%` }} />
      </div>
      <span className="absolute left-full ml-1.5 font-mono text-[10.5px] whitespace-nowrap text-muted">
        {cal.short(span.s)} – {cal.short(span.e)}
      </span>
    </div>
  );
}

export function Bar({
  it,
  span,
  isGhost,
  y,
  x,
  px,
  depth,
  crit,
  dragging,
  canEdit,
  onDown,
  onMove,
  onUp,
  onCancel,
}: {
  it: PlanItem;
  span: Span;
  isGhost: boolean;
  y: number;
  x: number;
  px: number;
  depth: 0 | 1;
  crit: boolean;
  dragging: boolean;
  canEdit: boolean;
  onDown: (e: RPointerEvent<HTMLDivElement>, it: PlanItem, span: Span, isGhost: boolean) => void;
  onMove: (e: RPointerEvent<HTMLDivElement>) => void;
  onUp: (it: PlanItem) => void;
  onCancel: () => void;
}) {
  const t = useT();
  const nav = useNavigate();
  const conflictText = useConflictText();
  const conflicts = it.conflicts ?? [];
  const ms = it.kind === "milestone";
  const wd = cal.workdays(span.s, span.e);
  const dur = ms
    ? cal.short(span.s)
    : isGhost
      ? t("projects.piano.toPlan")
      : t("projects.piano.daysShort", { count: wd });
  const w = (cal.diffDays(span.s, span.e) + 1) * px;
  const tone =
    it.state_category === "cancelled"
      ? "bg-hair text-muted" // i18n-ok: classi CSS
      : it.state_category === "done"
        ? "bg-muted text-bg" // i18n-ok: classi CSS
        : crit
          ? "bg-fg text-bg" // i18n-ok: classi CSS
          : "bg-accent text-accent-fg"; // i18n-ok: classi CSS
  const common = {
    role: "button" as const,
    tabIndex: 0,
    "aria-label": t("projects.piano.barAria", {
      title: it.title,
      from: cal.short(span.s),
      to: cal.short(span.e),
      what: dur,
    }),
    title:
      t("projects.piano.barTitle", {
        key: it.key,
        title: it.title,
        from: cal.shortYear(span.s),
        to: cal.shortYear(span.e),
        state: it.state,
        pct: Math.round(it.progress),
      }) + (conflicts.length ? `\n▲ ${conflicts.map(conflictText).join("\n▲ ")}` : ""),
    onPointerDown: (e: RPointerEvent<HTMLDivElement>) => onDown(e, it, span, isGhost),
    onPointerMove: onMove,
    onPointerUp: () => onUp(it),
    onPointerCancel: onCancel,
    onKeyDown: (e: React.KeyboardEvent) => {
      if (e.key === "Enter") nav({ to: "/e/$key", params: { key: it.key } });
    },
  };
  const cursor = canEdit ? (dragging ? "cursor-grabbing" : "cursor-grab") : "cursor-pointer";
  const ring = dragging ? "shadow-[0_0_0_2px_var(--accent)]" : "";
  const motion = { transition: dragging ? "none" : "left .18s ease, width .18s ease", touchAction: "none" as const };

  if (ms) {
    const done = it.state_category === "done";
    return (
      <div
        {...common}
        className={`absolute z-10 flex items-center justify-center select-none ${cursor}`}
        style={{ left: x + px / 2 - 11, top: y - 11, width: 22, height: 22, ...motion }}
      >
        <span
          aria-hidden="true"
          className={`block h-3.5 w-3.5 rotate-45 ${ring} ${isGhost ? "border border-dashed border-accent bg-sel" : done ? "bg-muted" : crit ? "bg-fg" : "bg-accent"}`}
        />
        <span className="pointer-events-none absolute left-full ml-1 font-mono text-[10.5px] whitespace-nowrap text-muted">
          {it.title} · {dur}
        </span>
      </div>
    );
  }
  const h = depth === 1 ? 16 : 22;
  return (
    <div
      {...common}
      className={`group absolute z-10 flex items-center overflow-visible select-none ${isGhost ? "border border-dashed border-accent bg-sel text-accent" : tone} ${cursor} ${ring}`}
      style={{ left: x, width: Math.max(w, 6), top: y - h / 2, height: h, ...motion }}
    >
      {!isGhost && it.progress > 0 && (
        <span
          aria-hidden="true"
          className="pointer-events-none absolute bottom-0 left-0 h-[3px] bg-bg/70"
          style={{ width: `${Math.min(100, it.progress)}%` }}
        />
      )}
      {canEdit && !isGhost && (
        <span className="absolute inset-y-0 left-0 w-1.5 cursor-ew-resize opacity-0 group-hover:bg-bg/40 group-hover:opacity-100" />
      )}
      {conflicts.length > 0 && !isGhost && (
        <span aria-hidden="true" className="shrink-0 pl-1 text-[10px] font-bold">
          ▲
        </span>
      )}
      <span className="truncate px-1.5 text-[11px] font-semibold whitespace-nowrap">{w > 70 ? dur : ""}</span>
      {canEdit && !isGhost && (
        <span className="absolute inset-y-0 right-0 w-1.5 cursor-ew-resize opacity-0 group-hover:bg-bg/40 group-hover:opacity-100" />
      )}
      {w <= 70 && (
        <span className="pointer-events-none absolute left-full ml-1.5 font-mono text-[10.5px] whitespace-nowrap text-muted">
          {dur}
        </span>
      )}
      {dragging && (
        <span className="pointer-events-none absolute -top-6 left-0 z-30 bg-fg px-1.5 py-0.5 font-mono text-[10.5px] whitespace-nowrap text-bg">
          {t("projects.piano.dragLabel", { from: cal.short(span.s), to: cal.short(span.e), days: wd })}
        </span>
      )}
    </div>
  );
}

/** La voce nella baseline in vigore, in trasparenza: una striscia sotto la barra, un rombo vuoto per la milestone. */
export function BaselineMark({
  it,
  y,
  depth,
  xOf,
  px,
}: {
  it: PlanItem;
  y: number;
  depth: 0 | 1;
  xOf: (d: number) => number;
  px: number;
}) {
  const t = useT();
  if (!it.baseline_start && !it.baseline_end) return null;
  const s = cal.parse(it.baseline_start ?? it.baseline_end!);
  const e = cal.parse(it.baseline_end ?? it.baseline_start!);
  const v = it.variance_days ?? 0;
  const title = t("projects.baseline.markTitle", {
    from: cal.shortYear(s),
    to: cal.shortYear(e),
    shift:
      v === 0
        ? t("projects.baseline.onBaseline")
        : t("projects.baseline.shift", { sign: v > 0 ? "+" : "−", count: Math.abs(v) }),
  });
  if (it.kind === "milestone") {
    return (
      <span
        aria-hidden="true"
        title={title}
        className="pointer-events-none absolute z-[9] block h-3.5 w-3.5 rotate-45 border border-dashed border-muted bg-hair/40"
        style={{ left: xOf(s) + px / 2 - 7, top: y - 7 }}
      />
    );
  }
  const h = depth === 1 ? 16 : 22;
  return (
    <span
      aria-hidden="true"
      title={title}
      className="pointer-events-none absolute z-[9] block border border-muted bg-muted/25"
      style={{ left: xOf(s), width: Math.max((cal.diffDays(s, e) + 1) * px, 6), top: y + h / 2 + 2, height: 5 }}
    />
  );
}
