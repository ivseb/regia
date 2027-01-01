import { useState } from "react";
import { ErrorNote } from "./ui";
import { tr as t } from "../i18n/core";
import { type ReleaseDetail } from "../api/releasesApi";
import { useScopeEdit } from "./useScope";
import { PlanAssignment } from "./PlanAssignment";
import { ScopeContents } from "./ScopeContents";
import { ReleaseHandoff } from "./ReleaseHandoff";

export function ScopeSummary({ d }: { d: ReleaseDetail }) {
  const p = d.plan,
    planned = p?.status === "planned",
    frozen = !!p?.frozen_at;
  const [name, set] = useState(p?.display_name ?? "");
  const [change, show] = useState(false);
  const m = useScopeEdit(() => show(false));
  const done = d.items.filter((i) => i.state_category === "done").length;
  const pending = d.items
    .filter((i) => i.state_category !== "done" && i.state_category !== "cancelled")
    .map((i) => i.key);
  const installed = d.arrived?.filter((e) => e.current).map((e) => e.environment) ?? [];
  const verified = d.items.filter((i) => i.proof === "manifest" || i.proof === "attested").length;
  if (p?.status === "cancelled") return null;
  return (
    <div className="flex min-w-0 flex-col gap-3 rounded-lg border border-hair bg-sel/30 p-4 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <strong className="text-base [overflow-wrap:anywhere]">
          {p?.display_name || t(planned ? "releases.scope.plannedItems" : "releases.scope.compare")}
        </strong>
        {planned && d.can_manage && (
          <button type="button" className="touch-44 text-accent underline" onClick={() => show(!change)}>
            {t(change ? "releases.scope.close" : "releases.scope.change")}
          </button>
        )}
      </div>
      {d.arrived?.some((a) => a.replaced_by) && (
        <div className="text-flag" data-testid="release-reconfirm">
          {d.arrived
            .filter((a) => a.replaced_by)
            .map((a) => (
              <div key={a.environment}>
                {a.environment} · {d.release.version} → {a.replaced_by}
                {a.artifact_changed && " · " + t("releases.desk.artifactChanged")}
              </div>
            ))}
          {t("releases.desk.recheck")}
        </div>
      )}
      <ScopeContents d={d} />
      <div className="grid gap-3 sm:grid-cols-3">
        {!!d.items.length && (
          <>
            <div>
              <div className="text-muted">{t("releases.scope.ready")}</div>
              <b>{t("releases.scope.total", { done, n: d.items.length })}</b>
              <progress
                aria-label={t("releases.scope.ready")}
                className="mt-1 block h-2 w-full"
                max={d.items.length || 1}
                value={done}
              />
            </div>
            <div>
              <div className="text-muted">{t(planned ? "releases.scope.todo" : "releases.scope.yes")}</div>
              <b>{planned ? pending.length : verified + " / " + d.items.length}</b>
            </div>
          </>
        )}
        <div>
          <div className="text-muted">{t(planned ? "releases.scope.technical" : "releases.scope.where")}</div>
          <b className="[overflow-wrap:anywhere]">
            {planned ? d.release.version : installed.join(", ") || t("releases.scope.noenv")}
          </b>
          {frozen && (
            <div>
              {t("releases.scope.frozen")} · {p.frozen_at!.slice(0, 10)}
            </div>
          )}
        </div>
      </div>
      {change && planned && (
        <div className="flex flex-col gap-3 border-t border-hair pt-3">
          <div className="flex flex-wrap items-end gap-2">
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label">{t("releases.scope.label")}</span>
              <input className="field" maxLength={160} value={name} onChange={(e) => set(e.target.value)} />
            </label>
            <button
              className="btn"
              type="button"
              disabled={m.isPending}
              onClick={() => m.mutate({ action: "name", plan: p.id, name })}
            >
              {t("releases.scope.save")}
            </button>
          </div>
          {!frozen && (
            <div>
              <p>{t("releases.scope.frozenTip")}</p>
              <button
                className="btn"
                disabled={m.isPending || !d.items.length || !!d.hidden}
                onClick={() => m.mutate({ action: "freeze", plan: p.id })}
              >
                {t("releases.scope.freeze")}
              </button>
            </div>
          )}
          {pending.length > 0 && (
            <div>
              <b>
                {t("releases.scope.later")} · {pending.length}
              </b>
              <PlanAssignment from={p.id} keys={pending} done={() => show(false)} />
            </div>
          )}
          <ErrorNote error={m.error} />
        </div>
      )}
      {m.isSuccess && <span role="status">{t("releases.scope.completed")}</span>}
      {!!d.removed?.length && (
        <details>
          <summary className="cursor-pointer">
            {t("releases.scope.moved")} · {d.removed.length}
          </summary>
          {d.removed.map((x, i) => (
            <div key={i} className="mt-2 [overflow-wrap:anywhere]">
              {x.key} · {x.at.slice(0, 10)} · {x.reason} {x.baseline && " · " + t("releases.scope.frozen")}
            </div>
          ))}
        </details>
      )}
      {p && <ReleaseHandoff d={d} plan={p.id} editable={!!planned && !!d.can_manage} />}
      {!planned && <span className="text-muted">{t("releases.scope.hint")}</span>}
    </div>
  );
}
