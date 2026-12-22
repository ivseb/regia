// Scheda della persona: le unità di cui fa parte (la principale per prima) e gli incarichi che ha sulle unità,
// diretti o tramite i suoi gruppi e le sue unità, con «Assegna incarico». I ruoli su tutta l'organizzazione stanno
// nella sezione Ruoli.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { assignmentsApi } from "../../api/assignmentsApi";
import type { AdminMember } from "../../api/adminApi";
import { dayText } from "../../api/substitutesApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { Tag } from "../../components/adminUi";
import { useT } from "../../i18n/react";
import { AssignDialog } from "./AssignDialog";

export function MemberUnits({ units, memberId }: { units: AdminMember["units"]; memberId: string }) {
  const t = useT();
  const q = useQuery({ queryKey: ["member-assignments", memberId], queryFn: () => assignmentsApi.ofMember(memberId) });
  const [assigning, setAssigning] = useState(false);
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
      <section className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <SectionTitle>{t("organization.person.assignments")}</SectionTitle>
          <button type="button" className="btn" onClick={() => setAssigning(true)}>
            {t("assignments.assign")}
          </button>
        </div>
        {onUnits.length > 0 && (
          <>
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
          </>
        )}
      </section>
      {assigning && (
        <AssignDialog
          member={memberId}
          admin
          queryKey={["member-assignments", memberId]}
          onClose={() => setAssigning(false)}
        />
      )}
    </>
  );
}
