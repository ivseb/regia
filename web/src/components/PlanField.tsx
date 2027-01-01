import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { tr as t } from "../i18n/core";
import { useScope, planLabel } from "./useScope";
import { PlanAssignment } from "./PlanAssignment";

export function PlanField({ item }: { item: string }) {
  const { plans, index, write, manage } = useScope();
  const [edit, set] = useState<string | null>(null);
  if (!plans.length) return null;
  const current = index.get(item) ?? [];
  return (
    <div className="flex min-w-0 flex-col gap-2 border-y border-hair py-3 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-1">
        <strong>{t("releases.scope.field")}</strong>
        {write && (
          <button className="touch-44 text-accent underline" onClick={() => set(edit === null ? "" : null)}>
            {t(edit === null ? "releases.scope.assign" : "releases.scope.close")}
          </button>
        )}
      </div>
      {!current.length && <span className="text-muted">{t("releases.scope.none")}</span>}
      {current.map((p) => (
        <div key={p.id}>
          <Link to="/releases/$id" params={{ id: p.id }} className="font-semibold [overflow-wrap:anywhere]">
            {planLabel(p)}
          </Link>
          {write && (manage || !p.frozen) && (
            <button className="touch-44 block text-accent underline" onClick={() => set(p.id)}>
              {t("releases.scope.change")}
            </button>
          )}
        </div>
      ))}
      {edit !== null && (
        <PlanAssignment key={edit} keys={[item]} from={edit || undefined} remove done={() => set(null)} />
      )}
    </div>
  );
}
