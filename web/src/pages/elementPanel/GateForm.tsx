// Un controllo da superare: come si chiama, che cosa deve essere vero e che cosa si legge se non lo è.
import type { Gate } from "../../api";
import { useT } from "../../i18n/react";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import type { Panel } from "./context";

export function GateForm({ p, gate }: { p: Panel; gate: Gate }) {
  const t = useT();
  const set = (fn: (g: Gate) => void) =>
    p.edit((s) => {
      const g = s.def.gates?.find((x) => x.key === gate.key);
      if (g) fn(g);
    });
  const used = p.s.def.transitions.filter((x) => x.gates?.includes(gate.key)).length;
  return (
    <div className="my-1 flex flex-col gap-3 bg-side p-3" data-testid="controllo">
      <label className="flex max-w-[460px] flex-col gap-1">
        <span className="label">{t("elementPanel.checkName")}</span>
        <input
          className="field"
          value={gate.name}
          maxLength={80}
          onChange={(e) => set((g) => (g.name = e.target.value))}
        />
      </label>
      {gate.check ? (
        <p className="m-0 text-muted">{t("elementPanel.checkBuiltIn")}</p>
      ) : (
        <ConditionBuilder
          label={t("elementPanel.checkTrue")}
          value={gate.condition ?? ""}
          onChange={(v) => set((g) => (g.condition = v))}
          facts={p.meta.facts}
          type={p.typeKey}
          sample={p.meta.sample}
          extraValues={{ state: p.s.def.phases.map((x) => x.name) }}
        />
      )}
      <label className="flex max-w-[640px] flex-col gap-1">
        <span className="label">{t("elementPanel.checkMessage")}</span>
        <input
          className="field"
          value={gate.message ?? ""}
          onChange={(e) => set((g) => (g.message = e.target.value))}
        />
      </label>
      {used > 1 && <p className="m-0 text-[13px] text-muted">{t("elementPanel.checkShared", { count: used })}</p>}
    </div>
  );
}
