import { Select } from "./select";
import { tr as t } from "../i18n/core";
import { useScope, planLabel } from "./useScope";

export function PlanSelect({
  value,
  set,
  exclude,
  all = false,
  creation = false,
}: {
  value: string;
  set: (id: string) => void;
  exclude?: string;
  all?: boolean;
  creation?: boolean;
}) {
  const { plans, manage, write } = useScope();
  const list = plans.filter((p) => p.id !== exclude && (all || !p.frozen || (!creation && manage)));
  if (creation && (!write || !list.length)) return null;
  return (
    <label className="flex min-w-0 max-w-full flex-col gap-1">
      <span className="label">
        {t(all ? "releases.scope.filter" : creation ? "releases.scope.field" : "releases.scope.to")}
      </span>
      <Select className="field max-w-full" value={value} onChange={(e) => set(e.target.value)}>
        <option value="">
          {t(all ? "releases.scope.all" : creation ? "releases.scope.none" : "releases.scope.pick")}
        </option>
        {all && <option value="-">{t("releases.scope.none")}</option>}
        {list.map((p) => (
          <option key={p.id} value={p.id}>
            {planLabel(p)}
            {p.frozen ? " · " + t("releases.scope.frozen") : ""}
          </option>
        ))}
      </Select>
    </label>
  );
}
