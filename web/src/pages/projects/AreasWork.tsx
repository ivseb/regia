import { GuidedEntry } from "../guided/GuidedEntry";
import { ImpactsTrace } from "./ImpactsTrace";
import { useMe } from "../../shell";
import { moduleOn } from "../../modules";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { projectKeys, projectsApi, type PlanItem } from "../../api/projectsApi";
import { useT } from "../../i18n/react";

export function usePiano(refKey: string) {
  return useQuery({
    queryKey: projectKeys.plan(refKey),
    queryFn: () => projectsApi.plan(refKey),
    retry: false,
    staleTime: 15_000,
  });
}

// La panoramica legge le stesse voci del piano. Le stime iniziali si consultano sulla richiesta,
// l'avanzamento si aggiorna sulla parte. Nessun campo copiato e nessuna stima sommata due volte.
export function AreasWork({ refKey }: { refKey: string }) {
  const t = useT();
  const { data } = usePiano(refKey);
  const demand = moduleOn(useMe().data, "demand");
  const [all, setAll] = useState(false);
  const parts = (data?.items ?? []).filter((p) => p.kind === "work_package" && !p.restricted && p.key);
  if (!parts.length) return null;
  const requests = (data?.project.requests ?? []).filter((r) => !r.restricted && r.key);
  const limit = 4;
  return (
    <section className="area-work" aria-labelledby="area-work-title" data-testid="lavoro-aree">
      <div className="flex items-center justify-between gap-2">
        <h2 className="m-0 text-[17px] font-bold" id="area-work-title">
          {t("ux.areas")}
        </h2>
        <span className="ux-tag">{t("ux.count", { count: parts.length })}</span>
      </div>
      <ul className="m-0 mt-2 list-none divide-y divide-hair border-y border-hair p-0">
        {(all ? parts : parts.slice(0, limit)).map((wp) => (
          <Part key={wp.id} wp={wp} />
        ))}
      </ul>
      {parts.length > limit && (
        <button type="button" className="btn btn-quiet mt-2" aria-expanded={all} onClick={() => setAll(!all)}>
          {all ? t("ux.less") : t("ux.rest", { n: parts.length - limit })}
        </button>
      )}
      {demand && data?.can_edit && requests.some((r) => r.carries_scope) && (
        <ImpactsTrace project={refKey} parts={parts.filter((p) => p.state_category !== "cancelled")} />
      )}
      {demand && requests.length === 1 && <GuidedEntry source={requests[0].key} />}
      {demand && requests.length > 0 && (
        <div className="mt-1 flex flex-wrap gap-x-4">
          {requests.map((r) => (
            <Link
              key={r.id}
              to="/e/$key"
              params={{ key: r.key }}
              search={{ tab: "analysis" }}
              className="touch-44 inline-flex items-center gap-2 font-semibold text-accent hover:underline"
            >
              {t("ux.estimate", { key: r.key })} <span aria-hidden="true">→</span>
            </Link>
          ))}
        </div>
      )}
    </section>
  );
}

function Part({ wp }: { wp: PlanItem }) {
  const demand = moduleOn(useMe().data, "demand");
  const t = useT();
  return (
    <li className="flex flex-col gap-1 py-3">
      <div className="flex items-baseline justify-between gap-3">
        <strong className="text-[15px] [overflow-wrap:anywhere]">{wp.application || wp.title}</strong>
        <span className="shrink-0 font-semibold text-muted">{wp.key}</span>
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-muted">
        {(wp.team || wp.supplier) && <span>{wp.team || wp.supplier}</span>}
        {wp.estimate_effort_days != null && (
          <span>{t("work.analysis.estimatedDays", { n: wp.estimate_effort_days })}</span>
        )}
        <span className="ux-tag">
          {wp.state}
          {wp.progress > 0 && " · " + wp.progress + "%"}
        </span>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-x-3">
        {demand && wp.impact?.key && (
          <Link
            to="/e/$key"
            params={{ key: wp.impact.key }}
            className="touch-44 inline-flex items-center gap-1.5 font-semibold text-accent hover:underline"
          >
            <span className="font-normal text-muted">{t("ux.origin")}</span> {wp.impact.key}
          </Link>
        )}
        <Link
          to="/e/$key"
          params={{ key: wp.key }}
          className="touch-44 ml-auto inline-flex items-center gap-2 font-semibold text-accent hover:underline"
        >
          {t("ux.part")} <span className="sr-only">{wp.key}</span>
          <span aria-hidden="true">→</span>
        </Link>
      </div>
    </li>
  );
}
