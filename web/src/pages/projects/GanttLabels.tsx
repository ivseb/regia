import { Link } from "@tanstack/react-router";
import { projectsApi, type Phase, type PlanItem, type ProjectPlan } from "../../api/projectsApi";
import { useT } from "../../i18n/react";
import { XDepChip } from "./CrossDeps";
import { RemovalAsked } from "./ChangeScope";
import { ConflictChip, PendingChip } from "./shared";
import { PhaseMenu, type Run } from "./PhaseControls";
import { H, modeLock, rowHeight, type Row } from "./plan-logic";
import { DELIVERY_MODES } from "./planEditing";
import { AddForm, InvolveForm, type Adding } from "./GanttForms";

type LabelProps = {
  row: Row;
  plan: ProjectPlan;
  canEdit: boolean;
  busy: boolean;
  vw: number;
  adding: Adding | null;
  setAdding: (a: Adding | null) => void;
  involving: string | null;
  setInvolving: (id: string | null) => void;
  involve: (it: PlanItem) => void;
  refKey: string;
  run: Run;
};

/** Lo stato del cancello in due parole; uno senza firma non è «da chiedere». */
const gateState = (t: ReturnType<typeof useT>, ph: Phase) =>
  t(ph.auto_gate ? "projects.autoGate.plan" : `projects.piano.gateStatus.${ph.gate_status}`);

export function LabelCell(p: LabelProps) {
  const t = useT();
  const { row: r } = p;
  if (r.k === "phase") {
    const ph = r.phase;
    return (
      // Il nome della fase si legge intero: sta in cima, a capo se serve; il cancello va sotto, non gli toglie posto.
      <div
        className="relative flex flex-col justify-end gap-1 border-b border-hair bg-hair/25 px-3 pb-1"
        style={{ height: H.phase }}
      >
        <div className="flex items-end gap-2">
          <span
            className="label min-w-0 flex-1 break-words leading-tight"
            title={ph?.name ?? t("projects.piano.noPhase")}
          >
            {ph?.name ?? t("projects.piano.noPhase")}
          </span>
          {ph && p.canEdit && <PhaseMenu phase={ph} phases={p.plan.phases} run={p.run} busy={p.busy} compact />}
          {ph && <span className="tabular shrink-0 font-mono text-[11px] text-muted">{Math.round(ph.progress)}%</span>}
        </div>
        {ph?.gate_enabled && (
          <span
            className="self-start border border-rule px-1 font-mono text-[10.5px] text-muted"
            title={t("projects.piano.gate", { status: gateState(t, ph) })}
          >
            {t("projects.piano.gate", { status: gateState(t, ph) })}
          </span>
        )}
      </div>
    );
  }
  if (r.k === "add") {
    const open = p.adding && p.adding.kind !== "act" && p.adding.phaseId === r.phaseId ? p.adding : null;
    return (
      <div className="relative flex items-center gap-1 border-b border-hair/60 px-2" style={{ height: H.add }}>
        <button
          className="btn btn-quiet px-1.5 text-[12px]"
          disabled={p.busy}
          onClick={() => p.setAdding({ kind: "wp", phaseId: r.phaseId })}
        >
          + {t("projects.piano.addWp")}
        </button>
        <button
          className="btn btn-quiet px-1.5 text-[12px]"
          disabled={p.busy}
          onClick={() => p.setAdding({ kind: "ms", phaseId: r.phaseId })}
        >
          + {t("projects.piano.addMilestone")}
        </button>
        {open && <AddForm {...p} adding={open} />}
      </div>
    );
  }
  if (r.k === "addact") {
    const open = p.adding?.kind === "act" && p.adding.wp.id === r.wp.id ? p.adding : null;
    return (
      <div className="relative flex items-center border-b border-hair/60 pl-8 pr-2" style={{ height: H.addact }}>
        <button
          className="btn btn-quiet px-1.5 text-[12px]"
          disabled={p.busy}
          onClick={() => p.setAdding({ kind: "act", wp: r.wp })}
        >
          + {t("projects.piano.addActivity")}
        </button>
        {open && <AddForm {...p} adding={open} />}
      </div>
    );
  }
  const it = r.it;
  const cancelled = it.state_category === "cancelled";
  const title = (
    <Link
      to="/e/$key"
      params={{ key: it.key }}
      className={`flex min-w-0 items-baseline gap-1.5 text-fg no-underline hover:underline ${cancelled ? "text-muted line-through" : ""}`}
    >
      <span className="shrink-0 font-mono text-[10.5px] text-muted">{it.key}</span>
      <span className={`truncate text-[12.5px] ${it.kind === "work_package" ? "font-semibold" : "font-medium"}`}>
        {it.title}
      </span>
    </Link>
  );
  if (it.kind !== "work_package") {
    return (
      <div
        className="flex items-center border-b border-hair/60 pr-3"
        style={{ height: rowHeight(r), paddingLeft: r.depth === 1 ? 32 : 12 }}
      >
        {it.kind === "milestone" && (
          <span aria-hidden="true" className="mr-2 inline-block h-2 w-2 shrink-0 rotate-45 bg-fg" />
        )}
        {title}
        <XDepChip deps={(p.plan.external ?? []).filter((d) => d.item_id === it.id)} />
      </div>
    );
  }
  const mode = it.delivery_mode;
  const lock = modeLock(it, p.plan.items);
  const lockText = lock
    ? t(lock === "epic" ? "projects.planMode.lockedEpic" : "projects.planMode.lockedActivities")
    : "";
  const planned = it.offer === "to_propose";
  return (
    <div className="relative flex flex-col justify-center gap-1 border-b border-hair/60 px-3" style={{ height: H.wp }}>
      {title}
      <div className="flex items-center gap-2">
        {p.canEdit ? (
          <div
            role="radiogroup"
            aria-label={t("projects.piano.modeLabel")}
            className="flex shrink-0 border border-rule text-[11px]"
          >
            {DELIVERY_MODES.map((m) => (
              <button
                key={m}
                role="radio"
                aria-checked={mode === m}
                disabled={p.busy || (!!lock && mode !== m)}
                title={lock && mode !== m ? lockText : undefined}
                className={`whitespace-nowrap px-2 py-0.5 ${mode === m ? "bg-fg text-bg" : "text-muted hover:text-fg"} disabled:cursor-not-allowed disabled:opacity-50`}
                onClick={() => mode !== m && p.run(() => projectsApi.updateItem(it.id, { delivery_mode: m }))}
              >
                {t(`projects.piano.mode.${m}`)}
              </button>
            ))}
          </div>
        ) : (
          mode && (
            <span className="border border-rule px-1.5 py-0.5 text-[11px] text-muted">
              {t(`projects.piano.mode.${mode}`)}
            </span>
          )
        )}
        {p.canEdit && lock && (
          <span className="min-w-0 truncate text-[10.5px] text-muted" title={lockText} data-testid="modo-bloccato">
            {lockText}
          </span>
        )}
        <RemovalAsked changeKey={it.removal_asked} />
        {p.canEdit && planned && (
          <button
            className="btn btn-quiet shrink-0 whitespace-nowrap px-1.5 text-[11.5px]"
            disabled={p.busy}
            onClick={() => p.involve(it)}
          >
            {t("projects.piano.involve")}
          </button>
        )}
        <ConflictChip conflicts={it.conflicts ?? []} />
        <XDepChip deps={(p.plan.external ?? []).filter((d) => d.item_id === it.id)} />
        <PendingChip count={it.claims_pending} />
        {mode === "agile" && it.epics.length > 0 && (
          <Link
            to="/e/$key"
            params={{ key: it.epics[0].key }}
            className="shrink-0 whitespace-nowrap font-mono text-[11px] text-accent"
          >
            {t("projects.piano.epic", { key: it.epics[0].key })}
          </Link>
        )}
      </div>
      {p.involving === it.id && <InvolveForm {...p} it={it} />}
    </div>
  );
}
