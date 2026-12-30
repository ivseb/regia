import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { PageHeader } from "../../shell";
import { ErrorNote, ago } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { useT } from "../../i18n/react";
import { useTypeNames } from "../../api/typesApi";
import { weekLabel } from "../../api/tempoApi";

/** Il passo arriva per sostituzione: «come sostituto di …» (Substitutes.tsx). */
function OnBehalf({ name }: { name: string }) {
  const t = useT();
  return (
    <span className="block text-[12.5px] text-flag" data-testid="inbox-sostituto">
      {t("substitutes.inbox.onBehalf", { name })}
    </span>
  );
}

export function Inbox() {
  const t = useT();
  const tn = useTypeNames();
  const inbox = useQuery({ queryKey: ["inbox"], queryFn: api.inbox });
  const items = inbox.data?.items ?? [];
  return (
    <>
      <PageHeader path={t("work.inbox.path")} title={t("work.inbox.title")} />
      <div className="overflow-x-auto px-4 md:px-7 pb-8">
        <ErrorNote error={inbox.error} />
        {inbox.data && items.length === 0 && <p className="text-muted">{t("work.inbox.empty")}</p>}
        {items.length > 0 && (
          <table className="w-full border-collapse tabular">
            <thead>
              <tr className="label h-9 text-left">
                <th scope="col" className="border-b-2 border-rule pr-3">
                  ID
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tn.name("business_request", t("work.inbox.col.request"))}
                </th>
                <th scope="col" className="hidden border-b-2 border-rule px-3 sm:table-cell">
                  {t("work.inbox.col.stage")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3 text-right">
                  {t("work.inbox.col.amount")}
                </th>
                <th scope="col" className="hidden border-b-2 border-rule pl-3 text-right sm:table-cell">
                  {t("work.inbox.col.waiting")}
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map((it) => (
                <tr key={it.step_id} className="border-b border-hair hover:bg-sel/50">
                  {it.approval_subject === "timesheet" ? (
                    <>
                      <td className="py-2.5 pr-3 font-mono text-[12px] font-medium whitespace-nowrap text-accent">
                        {t("work.inbox.timesheetStage")}
                      </td>
                      <td className="px-3 py-2.5">
                        <Link
                          to="/time"
                          search={{
                            week: it.timesheet_week ?? undefined,
                            person: it.timesheet_member ?? undefined,
                          }}
                          className="touch-44 inline-flex flex-wrap items-center gap-x-1.5 font-medium text-fg no-underline hover:underline"
                        >
                          {t("work.inbox.timesheetOpen", { name: it.title })}
                          {it.timesheet_week && (
                            <span className="font-normal text-muted">
                              · {t("work.inbox.timesheetWeek", { week: weekLabel(it.timesheet_week) })}
                            </span>
                          )}
                        </Link>
                        {it.on_behalf_of && <OnBehalf name={it.on_behalf_of} />}
                      </td>
                      <td className="hidden px-3 py-2.5 sm:table-cell">{t("work.inbox.timesheetStage")}</td>
                    </>
                  ) : (
                    <>
                      <td className="py-2.5 pr-3 font-mono text-[12px] font-medium whitespace-nowrap text-accent">
                        {it.element_key || t("separation.transfer.riga")}
                      </td>
                      <td className="px-3 py-2.5">
                        <Link
                          {...(it.element_key
                            ? ({
                                to: "/e/$key",
                                params: { key: it.element_key },
                                search: { tab: "approvals" },
                              } as const)
                            : ({ to: "/budget" } as const))}
                          className="touch-44 inline-flex items-center font-medium text-fg no-underline hover:underline"
                        >
                          {it.title}
                        </Link>
                        {it.on_behalf_of && <OnBehalf name={it.on_behalf_of} />}
                        {it.by_admin && <span className="block text-[12.5px] text-flag">{t("separation.dafare")}</span>}
                      </td>
                      <td className="hidden px-3 py-2.5 sm:table-cell">{it.stage}</td>
                    </>
                  )}
                  <td className="px-3 py-2.5 text-right font-mono text-[12px]">{moneyExact(it.amount_cents)}</td>
                  <td className="hidden py-2.5 pl-3 text-right text-[12px] text-muted sm:table-cell">
                    {ago(it.requested_at)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </>
  );
}
