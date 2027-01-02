// Quanto si resta al massimo in una fase e chi si avvisa se si va oltre. Il limite non blocca niente.
import { useState } from "react";
import type { Phase } from "../../api";
import { useT } from "../../i18n/react";
import { capital, listed, ownRoles, type Panel } from "./context";
import { same } from "./model";
import { Line, Options, TextButton, Value } from "./parts";

const MAX = 1000;

export function PhaseTime({ p }: { p: Panel }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const phase = p.s.def.phases.find((x) => same(x.name, p.phase));
  if (!phase || phase.category === "done" || phase.category === "cancelled") return null;
  const days = phase.max_days ?? 0;
  const who = phase.late_roles ?? [];
  const edit = (fn: (x: Phase) => void) =>
    p.edit((s) => {
      const x = s.def.phases.find((y) => same(y.name, p.phase));
      if (x) fn(x);
    });
  const roleName = (k: string) => p.meta.roles.find((r) => r.key === k)?.name ?? k;
  if (!p.canPath && !days) return null;
  // Con il primo limite si propone chi risponde dell'elemento: senza nessuno il limite si vede ma non avvisa.
  const setDays = (n: number) =>
    edit((x) => {
      x.max_days = n || undefined;
      if (!n) x.late_roles = undefined;
      else if (!days && !x.late_roles?.length) x.late_roles = p.responsible.slice(0, 2);
    });
  const own = ownRoles(p.meta, p.s.def);
  const roles = p.meta.roles.filter(
    (r) => own.has(r.key.toLowerCase()) || who.includes(r.key) || p.responsible.includes(r.key),
  );
  return (
    <>
      <Line label={t("elementPanel.time.label")}>
        {p.canPath ? (
          <label className="flex min-h-11 flex-wrap items-center gap-2 text-[15px]">
            {t("elementPanel.time.before")}
            <input
              type="number"
              min={0}
              max={MAX}
              inputMode="numeric"
              className="field w-20 tabular"
              value={days || ""}
              placeholder="—"
              aria-label={t("elementPanel.time.aria", { phase: p.phase })}
              onChange={(e) => setDays(Math.min(MAX, Math.max(0, Math.round(Number(e.target.value) || 0))))}
            />
            {t("elementPanel.time.after")}
          </label>
        ) : (
          <p className="m-0 py-2 text-[15px]">{t("elementPanel.time.read", { count: days })}</p>
        )}
        {!days && <p className="m-0 pb-1 text-[13px] text-muted">{t("elementPanel.time.none")}</p>}
      </Line>
      {days > 0 && (
        <Line label={t("elementPanel.time.late")}>
          <Value open={open} readOnly={!p.canPath} onClick={() => setOpen(!open)}>
            {who.length ? capital(listed(who.map(roleName))) : t("elementPanel.time.nobody")}
          </Value>
          {open && (
            <Options
              ask={t("elementPanel.time.ask")}
              many
              options={roles.map((r) => ({
                id: r.key,
                name: r.name,
                on: who.includes(r.key),
                pick: () =>
                  edit((x) => {
                    x.late_roles = who.includes(r.key) ? who.filter((k) => k !== r.key) : [...who, r.key];
                  }),
              }))}
            >
              <TextButton onClick={() => setOpen(false)}>{t("elementPanel.done")}</TextButton>
            </Options>
          )}
        </Line>
      )}
    </>
  );
}
