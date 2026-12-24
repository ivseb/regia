// I filtri dell'elenco delle persone: testo, reparto (con ciò che sta sotto), gruppo e stato.
import { useQuery } from "@tanstack/react-query";
import { orgApi } from "../../api";
import { adminApi } from "../../api/adminApi";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { NO_GROUP } from "./peopleModel";

export type PeopleSearch = { text: string; status: string; unit: string; group: string };
export const EMPTY_SEARCH: PeopleSearch = { text: "", status: "", unit: "", group: "" };

export function usePeopleFilterData() {
  const units = useQuery({ queryKey: ["org", "units", false], queryFn: () => orgApi.units({ archived: false }) });
  const groups = useQuery({ queryKey: ["admin-groups"], queryFn: adminApi.groups });
  return { units: units.data?.items ?? [], groups: groups.data?.items ?? [] };
}

export function PeopleFilters({
  value,
  onChange,
  units,
  groups,
}: ReturnType<typeof usePeopleFilterData> & { value: PeopleSearch; onChange: (v: PeopleSearch) => void }) {
  const t = useT();
  const set = (part: Partial<PeopleSearch>) => onChange({ ...value, ...part });
  return (
    <>
      <label className="flex min-w-[200px] flex-1 sm:max-w-xs">
        <span className="sr-only">{t("settings.common.cerca")}</span>
        <input
          className="field"
          placeholder={t("settings.admin.searchByNameOr")}
          value={value.text}
          onChange={(e) => set({ text: e.target.value })}
        />
      </label>
      {units.length > 1 && (
        <Select
          className="field w-auto max-w-[220px]"
          aria-label={t("organization.people.unit")}
          value={value.unit}
          onChange={(e) => set({ unit: e.target.value })}
        >
          <option value="">{t("organization.people.allUnits")}</option>
          {units.map((u) => (
            <option key={u.id} value={u.id}>
              {u.name}
            </option>
          ))}
        </Select>
      )}
      <Select
        className="field w-auto max-w-[220px]"
        aria-label={t("organization.people.group")}
        value={value.group}
        onChange={(e) => set({ group: e.target.value })}
      >
        <option value="">{t("organization.people.allGroups")}</option>
        <option value={NO_GROUP}>{t("organization.people.noGroup")}</option>
        {groups
          .filter((g) => !g.system)
          .map((g) => (
            <option key={g.id} value={g.id}>
              {g.name}
            </option>
          ))}
      </Select>
      <Select
        className="field w-auto"
        aria-label={t("settings.admin.stato")}
        value={value.status}
        onChange={(e) => set({ status: e.target.value })}
      >
        <option value="">{t("organization.people.anyStatus")}</option>
        <option value="active">{t("settings.admin.active_pl")}</option>
        <option value="invited">{t("settings.admin.invitees")}</option>
        <option value="suspended">{t("settings.admin.suspended")}</option>
      </Select>
    </>
  );
}
