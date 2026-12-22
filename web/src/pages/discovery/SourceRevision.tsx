import { useState } from "react";
import { useDebounced } from "../../lib/useDebounced";
import { Select } from "../../components/select";
import { useD, type Label, type View } from "./model";

const modes = {
  catalog: "scopeCatalog",
  branch: "scopeBranch",
  compare: "scopeCompare",
  production: "scopeProduction",
  release: "scopeRelease",
  vulnerability: "scopeVulnerability",
  project: "scopeProject",
} as const;
type Mode = keyof typeof modes;
const prompts: Partial<Record<Mode, Label>> = {
  branch: "branchValue",
  compare: "compareValue",
  project: "projectValue",
  vulnerability: "cveValue",
  release: "releaseValue",
};
const initial = { mode: "catalog" as Mode, value: "", environment: "", deep: false };

export function useRevision(view: View, repo: string) {
  const [state, set] = useState(initial);
  const { mode, deep } = state;
  const value = useDebounced(state.value.trim(), 500);
  const environment = useDebounced(state.environment.trim(), 500);
  const current = value === state.value.trim() && environment === state.environment.trim();
  const ready = !repo || (current && (!prompts[mode] || !!value));
  const mapping = repo
    ? { scope: mode === "catalog" ? "" : mode, value, environment, depth: deep ? "deep" : "" }
    : { scope: "", value: "", environment: "", depth: "" };
  const target = view.source_targets?.[repo];
  return { state, set, ready, mapping, target, reset: () => set(initial) };
}

export function SourceRevision({
  repo,
  view,
  config,
  busy,
  change,
}: {
  repo: string;
  view: View;
  config: ReturnType<typeof useRevision>;
  busy: boolean;
  change: () => void;
}) {
  const t = useD();
  const { state, set, target } = config;
  const { mode, deep } = state;
  const prompt = prompts[mode];
  const linked =
    repo === "@auto" ? Object.values(view.source_targets ?? {}).some((x) => x.repository) : !!target?.repository;
  const appVersion =
    repo === "@auto"
      ? Object.values(view.source_targets ?? {}).some((x) => x.application_version)
      : target?.application_version;
  const options = (Object.keys(modes) as Mode[]).filter((key) => {
    if (key === "catalog") return true;
    if (key === "branch" || key === "compare") return repo !== "@auto";
    if (key === "release") return !!(repo === "@auto" ? appVersion : target?.versions) && !!view.release_scope;
    if (key === "production") return !!appVersion && !!view.production_scope;
    return (
      linked &&
      (key !== "project" || view.projects) &&
      (key !== "vulnerability" || (!!appVersion && !!view.vulnerability_scope))
    );
  });
  const update = (patch: Partial<typeof state>) => {
    change();
    set({ ...state, ...patch });
  };
  return (
    <details className="min-w-0" data-testid="discovery-source-version">
      <summary className="cursor-pointer break-words">
        {t("codeVersion")} · {t(modes[mode])} {mode === "catalog" && target && (target.branch || "HEAD")}
      </summary>
      <fieldset className="mt-2 grid min-w-0 gap-2" disabled={busy}>
        <label>
          {t("codeVersion")}
          <Select
            className="field"
            value={mode}
            onChange={(e) => update({ mode: e.target.value as Mode, value: "", environment: "" })}
          >
            {options.map((key) => (
              <option key={key} value={key}>
                {t(modes[key])}
              </option>
            ))}
          </Select>
        </label>
        {prompt && (
          <label>
            {t(prompt)}
            <input
              className="field"
              maxLength={180}
              value={state.value}
              onChange={(e) => update({ value: e.target.value })}
            />
          </label>
        )}
        {["production", "release", "vulnerability"].includes(mode) && (
          <label>
            {t("sourceEnvironment")}
            <input
              className="field"
              maxLength={120}
              value={state.environment}
              onChange={(e) => update({ environment: e.target.value })}
            />
          </label>
        )}
        {mode !== "compare" && (
          <label className="flex items-start gap-2">
            <input type="checkbox" checked={deep} onChange={(e) => update({ deep: e.target.checked })} />
            {t("expandCode")}
          </label>
        )}
        <small>{t("sourceLimits")}</small>
      </fieldset>
    </details>
  );
}
