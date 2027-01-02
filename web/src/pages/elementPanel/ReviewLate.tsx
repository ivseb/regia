// Se qualcuno è in ritardo con una valutazione: chi si avvisa oltre a chi deve farla, e dopo quanti giorni.
import { useState } from "react";
import { useT } from "../../i18n/react";
import { capital, listed, ownRoles, type Panel } from "./context";
import { Line, Options, Value } from "./parts";
import type { ReviewState } from "./reviews";

/** Dopo quanti giorni si avvisano gli altri, se nessuno sceglie un numero. */
const LATE_DAYS = 3;

/** Cambia tempi e persone di una valutazione nello stato del pannello. */
export function useSet(p: Panel, x: ReviewState) {
  return (fn: (r: ReviewState) => void) =>
    p.edit((s) => {
      const r = s.reviews.find((y) => y.key === x.key);
      if (r) fn(r);
    });
}

export function Late({ p, x }: { p: Panel; x: ReviewState }) {
  const t = useT();
  const set = useSet(p, x);
  const [open, setOpen] = useState(false);
  const can = p.canPath && x.canEdit;
  const days = x.watch_days || x.escalation_days;
  const own = ownRoles(p.meta, p.s.def);
  const roles = p.meta.roles.filter(
    (r) => own.has(r.key.toLowerCase()) || p.responsible.includes(r.key) || x.watch_roles.includes(r.key),
  );
  const names = [
    ...(x.escalation_days ? [t("elementPanel.reviews.late.lead")] : []),
    ...(x.watch_days ? x.watch_roles.map((k) => p.meta.roles.find((r) => r.key === k)?.name ?? k) : []),
  ];
  const watch = (key: string) =>
    set((r) => {
      const now = r.watch_days ? r.watch_roles : [];
      r.watch_roles = now.includes(key) ? now.filter((k) => k !== key) : [...now, key];
      r.watch_days = r.watch_roles.length ? days || LATE_DAYS : 0;
    });
  return (
    <Line label={t("elementPanel.reviews.late.label")}>
      <span className="flex flex-wrap items-center gap-x-6">
        <Value open={open} readOnly={!can} onClick={() => setOpen(!open)}>
          {names.length
            ? t("elementPanel.reviews.late.and", { who: listed(names) })
            : t("elementPanel.reviews.late.onlyWho")}
        </Value>
        {names.length > 0 && (
          <label className="flex min-h-11 flex-wrap items-center gap-2 text-[15px]">
            {t("elementPanel.reviews.late.after")}
            <input
              type="number"
              min={1}
              max={120}
              inputMode="numeric"
              className="field w-20 tabular"
              disabled={!can}
              value={days || ""}
              aria-label={t("elementPanel.reviews.late.days")}
              onChange={(e) =>
                set((r) => {
                  const n = Math.min(120, Math.max(1, Math.round(Number(e.target.value) || 1)));
                  if (r.watch_days) r.watch_days = n;
                  if (r.escalation_days) r.escalation_days = n;
                })
              }
            />
            {t("elementPanel.reviews.late.unit")}
          </label>
        )}
      </span>
      {open && (
        <Options
          ask={t("elementPanel.reviews.late.ask")}
          many
          options={[
            {
              id: "lead",
              name: capital(t("elementPanel.reviews.late.lead")),
              on: x.escalation_days > 0,
              pick: () => set((r) => (r.escalation_days = r.escalation_days ? 0 : days || LATE_DAYS)),
            },
            ...roles.map((r) => ({
              id: r.key,
              name: r.name,
              on: x.watch_days > 0 && x.watch_roles.includes(r.key),
              pick: () => watch(r.key),
            })),
          ]}
        />
      )}
    </Line>
  );
}
