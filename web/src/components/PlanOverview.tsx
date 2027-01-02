import { usePages } from "./Pages";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { pathVisible } from "../modules";
import { useMe } from "../shell";
import { ErrorNote } from "./ui";
import { tr as t } from "../i18n/core";
import { releasesApi } from "../api/releasesApi";
import { PlanButton } from "../pages/devsecops/PlanButton";
import { ReleaseWindow } from "../pages/devsecops/ReleaseWindow";
import { useScope, planLabel } from "./useScope";
import { ScopeContents } from "./ScopeContents";

export function PlanOverview({ filter = "", selected }: { filter?: string; selected?: string }) {
  const { plans, error, manage } = useScope();
  const me = useMe();
  const navigate = useNavigate({ from: "/releases" });
  const result = plans.filter((p) =>
    [planLabel(p), p.change, ...p.keys].join(" ").toLowerCase().includes(filter.toLowerCase().trim()),
  );
  const slice = usePages(
    result,
    JSON.stringify([filter, selected]),
    20,
    result.findIndex((p) => p.id === selected),
  );
  const preview = useQuery({
    queryKey: ["release", selected],
    queryFn: () => releasesApi.release(selected!),
    enabled: !!selected && result.some((p) => p.id === selected),
  });
  return (
    <div className="flex min-w-0 flex-col gap-3 py-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <input
          type="search"
          aria-label={t("releases.scope.type")}
          className="field min-w-0 max-w-md flex-auto"
          value={filter}
          placeholder={t("releases.scope.type")}
          onChange={(e) =>
            navigate({ search: { view: "planning", filter: e.target.value || undefined }, replace: true })
          }
        />
        {manage !== undefined && <PlanButton canPlan={manage} />}
        {pathVisible(me.data, "/delivery/backlog") && (
          <Link className="btn no-underline" to="/delivery/backlog">
            {t("releases.scope.backlog")}
          </Link>
        )}
      </div>
      <ErrorNote error={error} />
      {!result.length && (
        <p>{t(filter.trim() && plans.length > 0 ? "releases.scope.none_filtered" : "releases.scope.nothing")}</p>
      )}
      {slice.controls}
      {slice.items.map((p) => (
        <article
          key={p.id}
          className="grid min-w-0 items-center gap-4 rounded-lg border border-hair p-4 md:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)_auto]"
        >
          <div className="min-w-0 [overflow-wrap:anywhere]">
            <div className="mb-1 text-[13px] text-muted">
              {p.date || "—"} · {p.environment} {p.frozen && " · " + t("releases.scope.frozen")}
            </div>
            <Link to="/releases/$id" params={{ id: p.id }} className="text-lg font-bold no-underline hover:underline">
              {p.name || p.version}
            </Link>
            <div>
              {p.team}
              {p.name && " · " + p.version}
            </div>
            <ReleaseWindow f={p.window} change={p.change} />
            <Link
              className="block text-sm"
              to="/releases"
              search={{
                view: "planning",
                filter: filter || undefined,
                plan_id: selected === p.id ? undefined : p.id,
              }}
              aria-expanded={selected === p.id}
            >
              {t(selected === p.id ? "releases.scope.close" : "releases.desk.content")}
            </Link>
          </div>
          <div>
            <div className="mb-1 text-xs text-muted">{t("releases.scope.ready")}</div>
            {p.keys.length > 0 && (
              <progress
                className="h-2 w-full accent-[var(--accent)]"
                aria-label={t("releases.scope.ready")}
                max={p.keys.length || 1}
                value={p.done}
              />
            )}
            <div className="mt-1 text-sm">
              {p.keys.length ? t("releases.scope.total", { done: p.done, n: p.keys.length }) : t("releases.desk.empty")}
            </div>
          </div>
          <Link to="/releases/$id" params={{ id: p.id }} className="btn no-underline">
            {t("releases.scope.manage")} →
          </Link>
          {selected === p.id && (
            <div className="col-span-full min-w-0 border-t border-hair pt-3" data-testid="plan-content">
              <ErrorNote error={preview.error} />
              {preview.data && <ScopeContents d={preview.data} />}
            </div>
          )}
        </article>
      ))}
    </div>
  );
}
