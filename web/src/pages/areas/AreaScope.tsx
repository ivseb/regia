import { useSyncExternalStore } from "react";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { areasApi } from "../../workAreasApi";
import { Select } from "../../select";
import { useT } from "../../i18n/react";
import { useLabels } from "./Fields";

// La scheda mantiene la scelta anche cambiando pagina. Una simulazione o un
// cambio di organizzazione usano una chiave diversa e i dati correnti del server.
const listeners = new Set<() => void>();
const subscribe = (fn: () => void) => {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
};
const local = new Map<string, string>();
function read(key: string) {
  try {
    return sessionStorage.getItem(key) ?? "";
  } catch {
    return local.get(key) ?? "";
  }
}

// Le modifiche ai gruppi e gli incarichi a termine arrivano anche da altre
// schermate. Ricontrolliamo il perimetro quando si torna alla scheda.
export const refreshArea = {
  gcTime: 0,
  refetchOnWindowFocus: "always",
  refetchOnMount: "always",
  refetchInterval: 60000,
} as const;

export function useAreaScope(member: string, active = false) {
  const key = "regia.work-area." + member;
  const current = useSyncExternalStore(subscribe, () => read(key));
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
  const select = (id: string) => {
    local.set(key, id);
    try {
      sessionStorage.setItem(key, id);
    } catch {
      /* La scelta resta in memoria quando lo spazio del browser è disabilitato. */
    }
    for (const fn of listeners) fn();
  };
  return { ...result, area: selected, filter: selected === "all" ? "" : selected, select };
}

export function AreaScope({ member, path }: { member: string; path: string }) {
  const { data, area, select } = useAreaScope(member);
  const l = useLabels();
  const t = useT();
  const navigate = useNavigate();
  if (!data?.areas.length || !data.explore) return null;
  return (
    <label className="grid min-w-0 gap-1 text-[13px]">
      {l("area")}
      <Select
        className="field w-full min-w-0"
        aria-label={t("areas.scope")}
        value={area}
        onChange={(e) => {
          select(e.target.value);
          if (path !== "/projects" && path !== "/requests") void navigate({ to: "/portal/areas" });
        }}
      >
        <option value="">{l("unfiltered")}</option>
        {data.areas.map((a) => (
          <option key={a.id} value={a.id}>
            {a.name}
          </option>
        ))}
        {area === "all" && <option value="all">{l("explore")}</option>}
      </Select>
    </label>
  );
}
