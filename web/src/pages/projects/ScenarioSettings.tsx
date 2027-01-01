import type { ProjectPlan } from "../../api/projectsApi";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";

export const field = "flex min-w-0 flex-col gap-1 text-[13px]";
const row = "grid grid-cols-[repeat(auto-fit,minmax(min(100%,14rem),1fr))] gap-3";

type Props = {
  delay: boolean;
  busy: boolean;
  move: string;
  days: number;
  parent: string;
  phase: string;
  from: string;
  options: ProjectPlan["items"];
  parents: ProjectPlan["items"];
  phases: ProjectPlan["phases"];
  setMove: (value: string) => void;
  setDays: (value: number) => void;
  setParent: (value: string) => void;
  setPhase: (value: string) => void;
  setFrom: (value: string) => void;
  compute: () => void;
};

export function ScenarioSettings({
  delay,
  busy,
  move,
  days,
  parent,
  phase,
  from,
  options,
  parents,
  phases,
  setMove,
  setDays,
  setParent,
  setPhase,
  setFrom,
  compute,
}: Props) {
  const t = useT();
  return (
    <>
      <div className={row}>
        {delay ? (
          <>
            <label className={field}>
              {t("ai.plan.voice")}
              <Select
                className="field"
                disabled={busy}
                value={move || options[0]?.id}
                onChange={(e) => {
                  setMove(e.target.value);
                }}
              >
                {options.map((i) => (
                  <option key={i.id} value={i.id}>
                    {i.key} · {i.title}
                  </option>
                ))}
              </Select>
            </label>
            <label className={field}>
              {t("ai.plan.days")}
              <input
                type="number"
                className="field"
                min={1}
                max={365}
                value={days || ""}
                onChange={(e) => {
                  setDays(Number(e.target.value));
                }}
              />
            </label>
          </>
        ) : (
          <>
            <label className={field}>
              {t("ai.plan.parent")}
              <Select
                className="field"
                disabled={busy}
                value={parent}
                onChange={(e) => {
                  setParent(e.target.value);
                }}
              >
                <option value="">{t("ai.plan.root")}</option>
                {parents.map((i) => (
                  <option key={i.id} value={i.id}>
                    {i.key} · {i.title}
                  </option>
                ))}
              </Select>
            </label>
            {!parent && (
              <label className={field}>
                {t("ai.plan.phase")}
                <Select
                  className="field"
                  disabled={busy}
                  value={phase}
                  onChange={(e) => {
                    setPhase(e.target.value);
                  }}
                >
                  <option value="">{t("ai.plan.none")}</option>
                  {phases
                    .filter((p) => !p.frozen && !["approved", "pending"].includes(p.gate_status))
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name}
                      </option>
                    ))}
                </Select>
              </label>
            )}
            <label className={field}>
              {t("ai.plan.from")}
              <input
                type="date"
                className="field"
                value={from}
                onChange={(e) => {
                  setFrom(e.target.value);
                }}
              />
            </label>
          </>
        )}
      </div>
      {delay && (
        <button
          type="button"
          className="btn self-start"
          disabled={days < 1 || days > 365 || !Number.isInteger(days)}
          onClick={() => compute()}
        >
          {t("ai.plan.check")}
        </button>
      )}
    </>
  );
}
