// I filtri dell'elenco delle persone: testo, reparto (con ciò che sta sotto), gruppo e stato.
import { useQuery } from "@tanstack/react-query";
import { orgApi } from "../../api";
import { adminApi } from "../../api/adminApi";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { useAddressText } from "../../lib/useAddressText";
import type { PeopleSearch } from "../../routeSearch";
import { NO_GROUP } from "./peopleModel";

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
}: ReturnType<typeof usePeopleFilterData> & { value: PeopleSearch; onChange: (part: PeopleSearch) => void }) {
  const t = useT();
  const [text, setText] = useAddressText(value.q ?? "", (q) => onChange({ q: q || undefined }));
  return (
    <>
      <label className="flex min-w-[200px] flex-1 sm:max-w-xs">
        <span className="sr-only">{t("settings.common.cerca")}</span>
        <input
          className="field"
          placeholder={t("settings.admin.searchByNameOr")}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </label>
      {(units.length > 1 || value.unit) && (
        <Select
          className="field w-auto max-w-[220px]"
          aria-label={t("organization.people.unit")}
          value={value.unit ?? ""}
          onChange={(e) => onChange({ unit: e.target.value || undefined })}
        >
          <option value="">{t("organization.people.allUnits")}</option>
          {units.map((u) => (
            <option key={u.id} value={u.id}>
              {u.name}
            </option>
          ))}
          {/* Un indirizzo salvato può citare un reparto archiviato o un gruppo di sistema: il filtro si vede lo stesso. */}
          {units.length > 0 && value.unit && !units.some((u) => u.id === value.unit) && (
            <option value={value.unit}>{t("organization.people.otherUnit")}</option>
          )}
        </Select>
      )}
      <Select
        className="field w-auto max-w-[220px]"
        aria-label={t("organization.people.group")}
        value={value.group ?? ""}
        onChange={(e) => onChange({ group: e.target.value || undefined })}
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
        {groups.length > 0 &&
          value.group &&
          value.group !== NO_GROUP &&
          !groups.some((g) => !g.system && g.id === value.group) && (
            <option value={value.group}>{t("organization.people.otherGroup")}</option>
          )}
      </Select>
      <Select
        className="field w-auto"
        aria-label={t("settings.admin.stato")}
        value={value.status ?? ""}
        onChange={(e) => onChange({ status: (e.target.value || undefined) as PeopleSearch["status"] })}
      >
        <option value="">{t("organization.people.anyStatus")}</option>
        <option value="active">{t("settings.admin.active_pl")}</option>
        <option value="invited">{t("settings.admin.invitees")}</option>
        <option value="suspended">{t("settings.admin.suspended")}</option>
      </Select>
    </>
  );
}
