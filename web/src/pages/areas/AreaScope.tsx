import { useEffect, useSyncExternalStore } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { areasApi } from "../../workAreasApi";
import { Select } from "../../select";
import { useT } from "../../i18n/react";
import { useLabels } from "./Fields";

import { observeArea, readArea, selectArea } from "../../areaContext";

// Le modifiche ai gruppi e gli incarichi a termine arrivano anche da altre
// schermate. Ricontrolliamo il perimetro quando si torna alla scheda.
export const refreshArea = {
  gcTime: 0,
  refetchOnWindowFocus: "always",
  refetchOnMount: "always",
  refetchInterval: 60000,
} as const;

export function useAreaScope(member: string, active = false) {
  const current = useSyncExternalStore(observeArea, () => readArea(member));
  const result = useQuery({
    queryKey: ["areas"],
    queryFn: areasApi.overview,
    enabled: !!member,
    refetchOnWindowFocus: "always",
    refetchInterval: active ? 60000 : false,
    staleTime: active ? 0 : 15000,
  });
  const data = result.data;
  const selected =
    (current === "all" && data?.explore) || data?.areas.some((a) => a.id === current)
      ? current
      : data?.shared && !data.areas.length
        ? "all"
        : "";
  useEffect(() => {
    if (data && current && current !== selected && current === readArea(member)) selectArea(member, "");
  }, [data, member, current, selected]);
  const select = (value: string) => selectArea(member, value);
  return { ...result, area: selected, filter: selected === "all" ? "" : selected, select };
}

export function AreaScope({ member, path }: { member: string; path: string }) {
  const { data, area, select, error } = useAreaScope(member);
  const l = useLabels();
  const t = useT();
  if (!member) return null;
  const choices = data?.areas ?? [];
  const overview = path === "/portal/areas";
  const personal = path === "/todo" || path.startsWith("/approvals") || path === "/notifications";
  return (
    <div className="flex w-full min-w-0 items-center gap-2 md:w-auto md:max-w-[80%] lg:max-w-[68%] 2xl:max-w-[58%]">
      <label className="flex min-w-0 flex-1 items-center gap-2 md:w-72 xl:w-96">
        <span className="shrink-0 text-[12px] font-medium text-muted max-lg:sr-only">{l("area")}</span>
        {data ? (
          <Select
            aria-label={t("areas.scope")}
            className="field min-h-10 min-w-0 flex-1 truncate font-semibold max-md:min-h-11"
            ellipsis
            disabled={!choices.length}
            value={area === "all" && (!overview || !choices.length) ? "" : area}
            onChange={(e) => select(e.target.value)}
          >
            <option value="">{l(!choices.length ? "whole" : overview ? "myAreas" : "unfiltered")}</option>
            {choices.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
            {overview && data.explore && choices.length > 0 && <option value="all">{l("explore")}</option>}
          </Select>
        ) : (
          <span className="truncate text-sm font-medium">{l(error ? "unavailable" : "area")}</span>
        )}
      </label>
      {area && area !== "all" && personal && (
        <span className="hidden text-xs text-muted xl:inline">{l("personalHint")}</span>
      )}
      {(!!choices.length || data?.shared || data?.admin) && !overview && (
        <Link className="btn shrink-0 text-sm max-md:min-h-11" to="/portal/areas">
          {l("openAreas")}
        </Link>
      )}
      {data?.admin && (
        <Link className="btn shrink-0 text-sm max-md:min-h-11" to="/settings/organization" title={t("areas.orgHome")}>
          {l("orgChart")}
        </Link>
      )}
    </div>
  );
}
