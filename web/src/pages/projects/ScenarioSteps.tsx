import type { Step } from "../../api/planScenarioApi";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { field } from "./ScenarioSettings";

type Props = {
  steps: Step[];
  busy: boolean;
  from: string;
  edit: (index: number, patch: Partial<Step>) => void;
  remove: (index: number) => void;
  compute: () => void;
};

export function ScenarioSteps({ steps, busy, from, edit, remove, compute }: Props) {
  const t = useT();
  return (
    <>
      <strong>{t("ai.plan.edit")}</strong>
      {steps.map((s, i) => (
        <div key={i} className="flex flex-col gap-1 border-t border-hair py-2">
          <div className="flex flex-wrap items-end gap-2">
            <label className={field + " flex-[2_1_15rem]"}>
              {i + 1} · {s.milestone ? t("ai.plan.milestone") : t("ai.plan.item")}
              <input
                className="field"
                value={s.title}
                maxLength={180}
                onChange={(e) => edit(i, { title: e.target.value })}
              />
            </label>
            {!s.milestone && (
              <label className={field}>
                {t("ai.plan.effort")}
                <input
                  type="number"
                  className="field w-32"
                  min={1}
                  max={120}
                  value={s.effort || ""}
                  onChange={(e) => edit(i, { effort: Number(e.target.value) })}
                />
              </label>
            )}
            <label className={field + " flex-[1_1_12rem]"}>
              {t("ai.plan.deps")}
              <Select
                className="field"
                disabled={busy}
                value={String(s.after)}
                onChange={(e) => edit(i, { after: Number(e.target.value) })}
              >
                <option value="0">{t("ai.plan.independent")}</option>
                {steps.slice(0, i).map((v, n) => (
                  <option key={n} value={n + 1}>
                    {n + 1} · {v.title}
                  </option>
                ))}
              </Select>
            </label>
            <button type="button" className="btn" onClick={() => remove(i)}>
              {t("ai.plan.remove")}
            </button>
          </div>
          {s.reason && <span className="text-[12.5px] text-muted">{s.reason}</span>}
        </div>
      ))}
      <button
        type="button"
        className="btn self-start"
        disabled={
          !from ||
          steps.some(
            (s) => !s.title.trim() || (!s.milestone && (!Number.isInteger(s.effort) || s.effort < 1 || s.effort > 120)),
          )
        }
        onClick={() => compute()}
      >
        {t("ai.plan.check")}
      </button>
    </>
  );
}
