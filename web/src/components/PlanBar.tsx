import { useState } from "react";
import { ErrorNote } from "./ui";
import { tr as t } from "../i18n/core";
import { useScope, type usePlanFilter, planLabel, useScopeEdit } from "./useScope";
import { PlanSelect } from "./PlanSelect";
import { PlanAssignment } from "./PlanAssignment";

export function PlanBar({
  view,
  selected,
  clear,
  editable,
}: {
  view: ReturnType<typeof usePlanFilter>;
  selected: string[];
  clear: () => void;
  editable: boolean;
}) {
  const [open, set] = useState(false);
  const { plans, write, manage } = useScope();
  const m = useScopeEdit(clear);
  if (!plans.length) return null;
  const plan = plans.find((p) => p.id === view.filter);
  return (
    <section className="mx-4 mb-3 flex min-w-0 flex-col gap-2 rounded-lg border border-hair p-3 text-sm md:mx-7">
      <div className="flex flex-wrap items-center gap-3">
        <button
          className="touch-44 font-semibold text-accent"
          type="button"
          aria-expanded={open}
          onClick={() => set(!open)}
        >
          {open ? "−" : "+"} {t("releases.scope.field")} · {plans.length}
        </button>
        {view.filter && (
          <button
            className="btn"
            onClick={() => {
              view.set("");
              clear();
            }}
          >
            {plan ? planLabel(plan) : t("releases.scope.none")} ×
          </button>
        )}
        {m.isSuccess && (
          <span role="status" className="text-ok">
            {t("releases.scope.completed")}
          </span>
        )}
        {editable && write && selected.length > 0 && (
          <>
            <b>{t("releases.scope.selected", { n: selected.length })}</b>
            <PlanAssignment keys={selected} done={clear} from={plan?.id} remove />
          </>
        )}
      </div>
      <ErrorNote error={m.error} />
      {open && (
        <>
          <div className="flex flex-wrap items-end gap-3">
            <PlanSelect
              all
              value={view.filter}
              set={(p) => {
                view.set(p);
                clear();
              }}
            />
            <span className="max-w-md text-muted">{t("releases.scope.tip")}</span>
          </div>
          <div className="grid max-h-56 gap-2 overflow-auto sm:grid-cols-2 xl:grid-cols-4">
            {plans.map((p) => (
              <button
                type="button"
                key={p.id}
                aria-pressed={p.id === view.filter}
                className="min-w-0 rounded-md border border-hair p-3 text-left hover:border-accent aria-pressed:bg-sel [overflow-wrap:anywhere]"
                onClick={() => {
                  view.set(p.id);
                  clear();
                }}
                onDragOver={(e) => {
                  if (
                    editable &&
                    write &&
                    (!p.frozen || manage) &&
                    e.dataTransfer.types.includes("application/x-regia-key") &&
                    !p.frozen
                  )
                    e.preventDefault();
                }}
                onDrop={(e) => {
                  e.preventDefault();
                  const k = e.dataTransfer.getData("application/x-regia-key");
                  if (k && !p.frozen && write && editable && !m.isPending)
                    m.mutate({
                      action: "assign",
                      plan: p.id,
                      keys: selected.includes(k) ? selected : [k],
                    });
                }}
              >
                <b>{planLabel(p)}</b>
                <span className="mt-1 block text-muted">
                  {p.date} · {p.keys.length} {p.frozen && t("releases.scope.frozen")}
                </span>
              </button>
            ))}
          </div>
        </>
      )}
    </section>
  );
}
