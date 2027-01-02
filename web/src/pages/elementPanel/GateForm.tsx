// Un controllo da superare: come si chiama, che cosa deve essere vero e che cosa si legge se non lo è.
import type { Gate } from "../../api";
import { useT } from "../../i18n/react";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { ownRoles, type Panel } from "./context";
import { Options } from "./parts";

export function GateForm({ p, gate }: { p: Panel; gate: Gate }) {
  const t = useT();
  const set = (fn: (g: Gate) => void) =>
    p.edit((s) => {
      const g = s.def.gates?.find((x) => x.key === gate.key);
      if (g) fn(g);
    });
  const own = ownRoles(p.meta, p.s.def);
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
      <Options
        ask={t("elementPanel.step.askCare")}
        many
        options={p.meta.roles
          .filter((r) => own.has(r.key.toLowerCase()) || p.responsible.includes(r.key) || gate.roles?.includes(r.key))
          .map((r) => ({
            id: r.key,
            name: r.name,
            on: !!gate.roles?.includes(r.key),
            pick: () =>
              set((g) => {
                const now = g.roles ?? [];
                g.roles = now.includes(r.key) ? now.filter((k) => k !== r.key) : [...now, r.key];
              }),
          }))}
      >
        <p className="m-0 text-[13px] text-muted">{t("elementPanel.step.careHelp")}</p>
      </Options>
      {used > 1 && <p className="m-0 text-[13px] text-muted">{t("elementPanel.checkShared", { count: used })}</p>}
    </div>
  );
}
