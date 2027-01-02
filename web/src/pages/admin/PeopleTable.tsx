// Le righe dell'elenco delle persone: chi è, in quale reparto sta, che cosa può fare detto a parole e da dove le arriva.
import { useMemo } from "react";
import type { AdminMember } from "../../api/adminApi";
import { Tag } from "../../components/adminUi";
import { SortTh, type SortProps } from "../../components/sorting";
import { ago } from "../../components/ui";
import { useT } from "../../i18n/react";
import { dutyName, useCoverage } from "../../lib/whoDoesWhat";
import { StatusTag, TYPE_LABELS, accessLabel } from "./memberLabels";
import { dutiesByMember, sourcesOf } from "./peopleModel";

/** Quante attività si leggono nella riga: le altre stanno nella scheda della persona. */
const SHOWN = 3;

export function PeopleTable({
  people,
  selected,
  me,
  onSelect,
  empty,
  sort,
  onSort,
}: SortProps & {
  people: AdminMember[];
  selected?: string;
  me?: string;
  onSelect: (id: string) => void;
  empty: boolean;
}) {
  const t = useT();
  const coverage = useCoverage();
  const duties = useMemo(() => dutiesByMember(coverage.data?.items ?? []), [coverage.data]);
  return (
    <table className="w-full border-collapse tabular">
      <thead>
        <tr className="label h-9 text-left">
          <SortTh
            field="name"
            label={t("settings.common.persona")}
            className="border-b-2 border-rule pr-3"
            sort={sort}
            onSort={onSort}
          />
          <SortTh
            field="unit"
            label={t("organization.people.unit")}
            className="hidden border-b-2 border-rule px-3 md:table-cell"
            sort={sort}
            onSort={onSort}
          />
          <th scope="col" className="hidden border-b-2 border-rule px-3 sm:table-cell">
            {t("organization.people.can")}
          </th>
          <SortTh
            field="last_login"
            label={t("settings.admin.accesso")}
            className="hidden border-b-2 border-rule pl-3 xl:table-cell"
            sort={sort}
            onSort={onSort}
          />
        </tr>
      </thead>
      <tbody>
        {people.map((m) => (
          <tr
            key={m.id}
            className={`border-b border-hair align-top ${selected === m.id ? "bg-sel" : "hover:bg-sel/50"}`}
          >
            <td className="py-2.5 pr-3">
              <Identity m={m} me={me} current={selected === m.id} onSelect={() => onSelect(m.id)} />
              <span className="mt-1.5 block text-[12.5px] sm:hidden">
                <Capabilities m={m} duties={coverage.data ? (duties.get(m.id) ?? []) : undefined} />
              </span>
            </td>
            <td className="hidden px-3 py-2.5 text-[13px] md:table-cell">
              <Units m={m} />
            </td>
            <td className="hidden max-w-[46ch] px-3 py-2.5 text-[13px] sm:table-cell">
              <Capabilities m={m} duties={coverage.data ? (duties.get(m.id) ?? []) : undefined} />
            </td>
            <td className="hidden py-2.5 pl-3 text-[12.5px] xl:table-cell">
              {accessLabel(m)}
              {m.mfa && <span className="text-ok"> · MFA</span>}
              <span className="block text-muted">
                {m.last_login_at
                  ? t("settings.admin.lastLoginAt", { when: ago(m.last_login_at) })
                  : t("settings.admin.neverEntered")}
              </span>
            </td>
          </tr>
        ))}
        {empty && (
          <tr>
            <td colSpan={4} className="py-8 text-muted">
              {t("scale.empty")}
            </td>
          </tr>
        )}
      </tbody>
    </table>
  );
}

function Identity({
  m,
  me,
  current,
  onSelect,
}: {
  m: AdminMember;
  me?: string;
  current: boolean;
  onSelect: () => void;
}) {
  const t = useT();
  return (
    <>
      <button
        className="touch-44 text-left font-medium text-fg hover:underline"
        aria-current={current ? "true" : undefined}
        onClick={onSelect}
      >
        {m.display_name}
      </button>
      {m.id === me && <span className="text-muted"> {t("settings.admin.tu")}</span>}
      <span className="block break-all text-[12px] text-muted">{m.email}</span>
      <span className="mt-1 flex flex-wrap gap-1">
        {m.status !== "active" && <StatusTag status={m.status} />}
        {m.member_type !== "standard" && <Tag>{TYPE_LABELS[m.member_type] ?? m.member_type}</Tag>}
        {m.origin === "oidc" && <Tag>{t("identity.badge.oidc")}</Tag>}
        {m.origin === "scim" && <Tag>{t("identity.badge.scim")}</Tag>}
        {m.status === "suspended" && m.suspended_source === "idp" && (
          <Tag tone="danger">{t("identity.badge.suspendedIdp")}</Tag>
        )}
        {m.only_viewer && <Tag tone="flag">{t("identity.badge.onlyViewer")}</Tag>}
      </span>
    </>
  );
}

function Units({ m }: { m: AdminMember }) {
  const t = useT();
  if (!m.units.length) return <span className="text-muted">{t("organization.people.noUnit")}</span>;
  // Della società fanno parte tutti: si scrive solo per chi non ha un reparto.
  const own = m.units.filter((u) => u.kind !== "company");
  return (own.length ? own : m.units).map((u) => (
    <span key={u.id} className="block">
      {u.name}
    </span>
  ));
}

function Capabilities({ m, duties }: { m: AdminMember; duties?: string[] }) {
  const t = useT();
  if (m.admin) return <span className="font-medium">{t("organization.people.everything")}</span>;
  if (!duties) return null;
  const { groups, direct } = sourcesOf(m);
  if (!duties.length && !m.roles.length)
    return (
      <span className={m.member_type === "standard" ? "text-flag" : "text-muted"}>
        {t(m.member_type === "standard" ? "organization.people.nothing" : "organization.people.ownOnly")}
      </span>
    );
  const names = duties.slice(0, SHOWN).map(dutyName);
  if (duties.length > SHOWN) names.push(t("organization.people.moreDuties", { count: duties.length - SHOWN }));
  return (
    <>
      <span className="block">{names.length ? names.join(" · ") : t("organization.people.readOnly")}</span>
      <span className="block text-[12px] text-muted">
        {groups.length > 0 && t("organization.people.fromGroups", { count: groups.length, groups: groups.join(", ") })}
        {groups.length > 0 && direct && " · "}
        {direct && t("organization.people.direct")}
      </span>
    </>
  );
}
