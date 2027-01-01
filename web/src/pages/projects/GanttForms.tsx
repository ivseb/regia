import type { Run } from "./PhaseControls";
import { useState } from "react";
import { projectsApi, type DeliveryMode, type PlanItem, type ProjectPlan, propose } from "../../api/projectsApi";
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";
import { H } from "./plan-logic";
import * as cal from "../../lib/calendar";
import { DELIVERY_MODES } from "./planEditing";

export type Adding =
  { kind: "wp"; phaseId: string | null } | { kind: "ms"; phaseId: string | null } | { kind: "act"; wp: PlanItem };

type FormProps = { vw: number; busy: boolean; run: Run };

/** Contenitore di un modulo in linea: si estende sopra il Gantt per tutta la larghezza visibile. */
function Overlay({ vw, children, label }: { vw: number; children: React.ReactNode; label: string }) {
  return (
    <div
      role="group"
      aria-label={label}
      className="absolute top-0 left-0 z-40 flex flex-wrap items-center gap-2 border border-rule bg-bg p-2"
      style={{ width: Math.max(280, vw - 2), minHeight: H.add }}
    >
      {children}
    </div>
  );
}

export function AddForm(
  p: FormProps & { adding: Adding; setAdding: (adding: Adding | null) => void; plan: ProjectPlan; refKey: string },
) {
  const t = useT();
  const a = p.adding;
  const template = p.plan.project.template;
  const [title, setTitle] = useState("");
  const [date, setDate] = useState(cal.fmt(cal.nextWorkday(cal.today())));
  const [mode, setMode] = useState<DeliveryMode>(
    template === "waterfall" ? "waterfall" : template === "contract" ? "supplier" : "agile",
  );
  const ok = title.trim() !== "" && (a.kind !== "ms" || date !== "");
  const label =
    a.kind === "wp"
      ? t("projects.piano.addWp")
      : a.kind === "ms"
        ? t("projects.piano.addMilestone")
        : t("projects.piano.addActivity");

  function submit() {
    if (!ok || p.busy) return;
    const name = title.trim();
    const phase = a.kind !== "act" && a.phaseId ? { phase_id: a.phaseId } : {};
    p.setAdding(null);
    if (a.kind === "wp")
      p.run(() =>
        projectsApi.createItem(p.refKey, { kind: "work_package", title: name, delivery_mode: mode, ...phase }),
      );
    else if (a.kind === "ms")
      p.run(() => projectsApi.createItem(p.refKey, { kind: "milestone", title: name, date, ...phase }));
    else p.run(() => projectsApi.createItem(p.refKey, { kind: "plan_activity", title: name, parent_id: a.wp.id }));
  }

  return (
    <Overlay vw={p.vw} label={label}>
      <input
        autoFocus
        className="field min-w-0 flex-1 basis-40"
        aria-label={t("projects.piano.titleLabel")}
        placeholder={t("projects.piano.titleLabel")}
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") submit();
          if (e.key === "Escape") p.setAdding(null);
        }}
      />
      {a.kind === "wp" && (
        <div
          role="radiogroup"
          aria-label={t("projects.piano.modeLabel")}
          className="flex border border-rule text-[12px]"
        >
          {DELIVERY_MODES.map((m) => (
            <button
              key={m}
              role="radio"
              aria-checked={mode === m}
              className={`touch-44 px-2.5 py-1.5 ${mode === m ? "bg-fg text-bg" : "text-muted hover:text-fg"}`}
              onClick={() => setMode(m)}
            >
              {t(`projects.piano.mode.${m}`)}
            </button>
          ))}
        </div>
      )}
      {a.kind === "ms" && (
        <input
          type="date"
          className="field"
          aria-label={t("projects.piano.dateLabel")}
          value={date}
          onChange={(e) => setDate(e.target.value)}
        />
      )}
      <button className="btn btn-primary" disabled={!ok || p.busy} onClick={submit}>
        {t("projects.piano.add")}
      </button>
      <button className="btn" onClick={() => p.setAdding(null)}>
        {t("projects.piano.cancel")}
      </button>
    </Overlay>
  );
}

/** «Coinvolgi il team» senza responsabile: si sceglie il team, poi il work package passa a «Proposto». */
export function InvolveForm(p: FormProps & { it: PlanItem; setInvolving: (id: string | null) => void }) {
  const t = useT();
  const [team, setTeam] = useState("");
  return (
    <Overlay vw={p.vw} label={t("projects.piano.involve")}>
      <div className="min-w-0 flex-1 basis-48">
        <EntitySelect
          kind="team"
          value={team}
          onChange={setTeam}
          aria-label={t("projects.piano.teamLabel")}
          placeholder={t("projects.piano.teamLabel")}
        />
      </div>
      <button
        className="btn btn-primary"
        disabled={!team || p.busy}
        onClick={() => {
          p.setInvolving(null);
          p.run(async () => {
            await projectsApi.updateItem(p.it.id, { team_id: team });
            await propose(p.it.id);
          });
        }}
      >
        {t("projects.piano.involveGo")}
      </button>
      <button className="btn" onClick={() => p.setInvolving(null)}>
        {t("projects.piano.cancel")}
      </button>
    </Overlay>
  );
}
