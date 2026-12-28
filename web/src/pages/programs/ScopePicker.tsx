import { useEffect, useSyncExternalStore } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { programsApi } from "../../api/programsApi";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { useLabels } from "./Fields";

import { observeScope, readScope, selectScope } from "../../lib/scopeContext";

// Le modifiche ai gruppi e gli incarichi a termine arrivano anche da altre
// schermate. Ricontrolliamo il perimetro quando si torna alla scheda.
export const refreshScope = {
  gcTime: 0,
  refetchOnWindowFocus: "always",
  refetchOnMount: "always",
  refetchInterval: 60000,
} as const;

export function useHeaderScope(member: string, active = false) {
  const current = useSyncExternalStore(observeScope, () => readScope(member));
  const result = useQuery({
    queryKey: ["programs"],
    queryFn: programsApi.overview,
    enabled: !!member,
    refetchOnWindowFocus: "always",
    refetchInterval: active ? 60000 : false,
    staleTime: active ? 0 : 15000,
  });
  const data = result.data;
  const selected =
    (current === "all" && data?.explore) ||
    data?.programs.some((a) => a.id === current) ||
    data?.units?.some((u) => u.id === current)
      ? current
      : data?.shared && !data.programs.length
        ? "all"
        : "";
  useEffect(() => {
    if (data && current && current !== selected && current === readScope(member)) selectScope(member, "");
  }, [data, member, current, selected]);
  const select = (value: string) => selectScope(member, value);
  return { ...result, program: selected, filter: selected === "all" ? "" : selected, select };
}

// Pagine senza elenchi che il perimetro restringe: qui il selettore non cambierebbe niente.
const UNSCOPED = ["/my-units", "/settings/organization"];

/** `bar`: lo stile della striscia che contiene il selettore; senza niente da mostrare non c'è nemmeno la striscia. */
export function ScopePicker({ member, path, bar }: { member: string; path: string; bar?: string }) {
  const { data, program, filter, select, error } = useHeaderScope(member);
  const l = useLabels();
  const t = useT();
  if (!member) return null;
  const choices = data?.programs ?? [];
  const units = data?.units ?? [];
  const overview = path === "/portal/programs";
  const personal = ["/todo", "/home", "/notifications"].includes(path) || /^\/(approvals|charts)/.test(path);
  // Con una sola unità e nessun programma non c'è niente fra cui scegliere. Finché l'elenco non arriva si mostra solo
  // a chi un perimetro lo ha già scelto, per non far comparire e sparire la striscia a tutti gli altri.
  const nothingToChoose = data ? !choices.length && units.length < 2 && !filter : !error && !readScope(member);
  const picker = !nothingToChoose && !UNSCOPED.some((p) => path === p || path.startsWith(p + "/"));
  const programs = (!!choices.length || data?.shared || data?.admin) && !overview;
  if (!picker && !programs && !data?.admin) return null;
  const content = (
    <div className="flex w-full min-w-0 items-center gap-2 md:w-auto md:max-w-[80%] lg:max-w-[68%] 2xl:max-w-[58%]">
      {picker && (
        <label className="flex min-w-0 flex-1 items-center gap-2 md:w-72 xl:w-96">
          <span className="shrink-0 text-[12px] font-medium text-muted max-lg:sr-only">{l("perimeter")}</span>
          {data ? (
            <Select
              aria-label={t("programs.scope")}
              className="field min-h-10 min-w-0 flex-1 truncate font-semibold max-md:min-h-11"
              ellipsis
              value={program === "all" && (!overview || !choices.length) ? "" : program}
              onChange={(e) => select(e.target.value)}
            >
              <option value="">{l(overview ? "myPrograms" : "unfiltered")}</option>
              {choices.length > 0 && (
                <optgroup label={l("programs")}>
                  {choices.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name}
                    </option>
                  ))}
                </optgroup>
              )}
              {units.length > 0 && (
                <optgroup label={l("units")}>
                  {units.map((u) => (
                    <option key={u.id} value={u.id}>
                      {"\u2002".repeat(u.depth * 2) + u.name}
                    </option>
                  ))}
                </optgroup>
              )}
              {overview && data.explore && choices.length > 0 && <option value="all">{l("explore")}</option>}
            </Select>
          ) : (
            <span className="truncate text-sm font-medium">{l(error ? "unavailable" : "perimeter")}</span>
          )}
        </label>
      )}
      {picker && program && program !== "all" && personal && (
        <span className="hidden text-xs text-muted xl:inline">{l("personalHint")}</span>
      )}
      {programs && (
        <Link className="btn shrink-0 text-sm max-md:min-h-11" to="/portal/programs">
          {l("openPrograms")}
        </Link>
      )}
      {data?.admin && (
        <Link
          className="btn shrink-0 text-sm max-md:min-h-11"
          to="/settings/organization"
          title={t("programs.orgHome")}
        >
          {l("orgChart")}
        </Link>
      )}
    </div>
  );
  return bar ? <div className={bar}>{content}</div> : content;
}
