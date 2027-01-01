import { Link } from "@tanstack/react-router";
import type { PlanItem, ProjectPlan } from "../../api/projectsApi";
import { useT } from "../../i18n/react";
import { ConflictChip, PendingChip, useConflictText } from "./shared";
import { itemsByPhase } from "./plan-logic";
import * as cal from "../../lib/calendar";
import { EmptyPlan } from "./EmptyPlan";

function dateRange(it: { start: string | null; end: string | null }, t: ReturnType<typeof useT>): string {
  if (!it.start) return t("projects.piano.noDates");
  const s = cal.parse(it.start);
  const e = cal.parse(it.end ?? it.start);
  return s === e ? cal.shortYear(s) : t("projects.piano.range", { from: cal.short(s), to: cal.shortYear(e) });
}

/** Le voci senza fase, sotto l'elenco delle fasi (solo telefono). */
export function PhoneRows({ plan }: { plan: ProjectPlan }) {
  const t = useT();
  if (!plan.items.some((i) => !i.phase_id || !plan.phases.some((p) => p.id === i.phase_id))) return null;
  return (
    <section className="flex flex-col" aria-label={t("projects.piano.noPhase")}>
      <h3 className="label m-0 border-b-2 border-rule pb-1.5">{t("projects.piano.noPhase")}</h3>
      <PhoneItems plan={plan} phaseId={null} />
    </section>
  );
}

/** Le voci di una fase (o senza fase) come elenco per il telefono. */
export function PhoneItems({ plan, phaseId }: { plan: ProjectPlan; phaseId: string | null }) {
  const t = useT();
  const conflictText = useConflictText();
  const rows = itemsByPhase(plan.phases, plan.items, new Map(), new Map(), false);
  const group: { it: PlanItem; depth: number }[] = [];
  let on = false;
  for (const r of rows) {
    if (r.k === "phase") on = (r.phase?.id ?? null) === phaseId;
    else if (r.k === "item" && on) group.push({ it: r.it, depth: r.depth });
  }
  if (plan.items.length === 0) return phaseId === null ? <EmptyPlan canEdit={plan.can_edit} /> : null;
  if (group.length === 0) return null;
  return (
    <ul className="m-0 list-none p-0">
      {group.map(({ it, depth }) => (
        <li key={it.id} className="border-b border-hair/60" style={{ paddingLeft: depth * 16 }}>
          <Link
            to="/e/$key"
            params={{ key: it.key }}
            className="touch-44 flex flex-col gap-1 py-2 text-fg no-underline"
          >
            <span
              className={`flex items-baseline gap-2 text-[14px] font-medium ${it.state_category === "cancelled" ? "text-muted line-through" : ""}`}
            >
              {it.kind === "milestone" && (
                <span aria-hidden="true" className="inline-block h-2.5 w-2.5 shrink-0 rotate-45 bg-fg" />
              )}
              <span className="min-w-0 flex-1 truncate">{it.title}</span>
              <span className="tabular font-mono text-[12px] text-muted">{Math.round(it.progress)}%</span>
            </span>
            {it.kind !== "milestone" && (
              <span
                className="block h-1.5 bg-hair"
                role="progressbar"
                aria-valuenow={Math.round(it.progress)}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-label={it.title}
              >
                <span
                  className="block h-full bg-accent"
                  style={{ width: `${Math.min(100, Math.max(0, it.progress))}%` }}
                />
              </span>
            )}
            {(it.conflicts?.length || it.claims_pending > 0) && (
              <span className="flex flex-wrap items-center gap-1.5">
                <ConflictChip conflicts={it.conflicts ?? []} />
                <PendingChip count={it.claims_pending} />
              </span>
            )}
            {it.conflicts?.map((c) => (
              <span key={c.item_id + c.application_id} className="text-[12px] text-flag">
                {conflictText(c)}
              </span>
            ))}
            <span className="flex flex-wrap gap-x-3 font-mono text-[11px] text-muted">
              <span>{it.key}</span>
              {it.delivery_mode && <span>{t(`projects.piano.mode.${it.delivery_mode}`)}</span>}
              <span>{dateRange(it, t)}</span>
              {plan.baseline && it.in_baseline && (
                <span>
                  {t("projects.baseline.phone", {
                    dates: dateRange({ start: it.baseline_start, end: it.baseline_end }, t),
                  })}
                  {it.variance_days
                    ? ` ${t("projects.baseline.shift", { sign: it.variance_days > 0 ? "+" : "−", count: Math.abs(it.variance_days) })}`
                    : ""}
                </span>
              )}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
