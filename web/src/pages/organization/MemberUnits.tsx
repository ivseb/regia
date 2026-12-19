// Scheda della persona: le unità di cui fa parte (la principale per prima) e gli incarichi che ha sulle unità,
// diretti o tramite i suoi gruppi e le sue unità. I ruoli su tutta l'organizzazione stanno nella sezione Ruoli.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { assignmentsApi } from "../../assignmentsApi";
import type { AdminMember } from "../../adminApi";
import { dayText } from "../../substitutesApi";
import { ErrorNote, SectionTitle } from "../../ui";
import { Tag } from "../adminUi";
import { useT } from "../../i18n/react";

export function MemberUnits({ units, memberId }: { units: AdminMember["units"]; memberId: string }) {
  const t = useT();
  const q = useQuery({ queryKey: ["member-assignments", memberId], queryFn: () => assignmentsApi.ofMember(memberId) });
  const onUnits = (q.data?.items ?? []).filter((a) => a.unit_id && a.active);
  return (
    <>
      {units.length > 0 && (
        <section className="flex flex-col gap-2">
          <SectionTitle>{t("organization.person.units")}</SectionTitle>
          <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0">
            {units.map((u) => (
              <li key={u.id} className="flex items-center gap-1.5">
                <span>{u.name}</span>
                <span className="text-[12px] text-muted">
                  {t(`budget.org.kind.${u.kind}` as "budget.org.kind.team")}
                </span>
                {u.primary && <Tag tone="muted">{t("organization.person.primary")}</Tag>}
              </li>
            ))}
          </ul>
        </section>
      )}
      <ErrorNote error={q.error} />
      {onUnits.length > 0 && (
        <section className="flex flex-col gap-2">
          <SectionTitle>{t("organization.person.assignments")}</SectionTitle>
          <ul className="m-0 flex list-none flex-col p-0">
            {onUnits.map((a) => (
              <li key={a.id} className="flex flex-col gap-0.5 border-b border-hair py-1.5">
                <span>
                  <strong>{a.role_name}</strong> · {a.unit_name}
                  {a.only_this_unit && <span className="text-muted"> · {t("assignments.onlyHere")}</span>}
                </span>
                <span className="text-[12px] text-muted">
                  {a.holder_kind !== "member" && t("organization.person.through", { name: a.holder_name }) + " · "}
                  {a.until
                    ? t("assignments.untilDate", { date: dayText(a.until.slice(0, 10)) })
                    : t("assignments.since", { date: dayText(a.from.slice(0, 10)) })}
                  {" · " +
                    (a.origin === "idp_rule" ? t("identity.origin.idpRule") : t(`assignments.origin.${a.origin}`))}
                </span>
              </li>
            ))}
          </ul>
          <Link to="/settings/organization" className="text-[12.5px] text-accent">
            {t("organization.person.manageOnUnit")}
          </Link>
        </section>
      )}
    </>
  );
}
