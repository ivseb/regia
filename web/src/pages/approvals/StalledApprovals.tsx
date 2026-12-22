import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { approvalsApi, type OpenApproval } from "../../api/approvalsApi";
import { PageHeader } from "../../shell";
import { ErrorNote, ago } from "../../components/ui";
import { Chip } from "../todo/TodoParts";
import { moneyExact } from "../../lib/money";
import { useT } from "../../i18n/react";
import { weekLabel } from "../../api/tempoApi";

// Approvazioni ferme (internal/engine/approval/stalled.go): chi amministra un iter vede le richieste
// aperte, prima quelle che nessuno può decidere e poi le scadute. Le azioni (sollecita, riassegna,
// decidi d'ufficio) stanno sulla scheda dell'elemento, dove c'è anche ciò che si decide.

const TONE = { nobody: "danger", overdue: "flag", waiting: "" } as const;

function Row({ it }: { it: OpenApproval }) {
  const t = useT();
  const timesheet = it.subject === "timesheet";
  return (
    <tr className="border-b border-hair align-top hover:bg-sel/50" data-testid={`ferma-${it.why}`}>
      <td className="py-2.5 pr-3 font-mono text-[12px] font-medium whitespace-nowrap text-accent">
        {timesheet ? t("work.inbox.timesheetStage") : it.element_key || t("separation.transfer.riga")}
      </td>
      <td className="px-3 py-2.5">
        {timesheet ? (
          <Link
            to="/time"
            search={{ week: it.timesheet_week ?? undefined, person: it.timesheet_member ?? undefined }}
            className="touch-44 inline-flex flex-wrap items-center gap-x-1.5 font-medium text-fg no-underline hover:underline"
          >
            {t("work.inbox.timesheetOpen", { name: it.title })}
            {it.timesheet_week && (
              <span className="font-normal text-muted">
                · {t("work.inbox.timesheetWeek", { week: weekLabel(it.timesheet_week) })}
              </span>
            )}
          </Link>
        ) : (
          <Link
            {...(it.element_key
              ? ({ to: "/e/$key", params: { key: it.element_key }, search: { tab: "approvals" } } as const)
              : ({ to: "/budget" } as const))}
            className="touch-44 inline-flex items-center font-medium text-fg no-underline hover:underline"
          >
            {it.title}
          </Link>
        )}
        <span className="block text-[12.5px] text-muted">
          {it.stage}
          {it.requested_by ? ` · ${t("stalled.requestedBy", { name: it.requested_by })}` : ""}
          {it.amount_cents != null ? ` · ${moneyExact(it.amount_cents)}` : ""}
        </span>
      </td>
      <td className="px-3 py-2.5">
        <span className="approval-caption">{t("stalled.col.waiting")}</span>
        {it.waiting || t("stalled.noOne")}
        {it.why === "nobody" && (
          <span className="block max-w-sm text-[12.5px] text-muted">{t("stalled.nobody.hint")}</span>
        )}
      </td>
      <td className="px-3 py-2.5 whitespace-nowrap">
        <Chip tone={TONE[it.why]}>{t(`stalled.why.${it.why}`)}</Chip>
        {it.due_at && (
          <span className="block text-[12.5px] text-muted">
            {t("stalled.due", { date: new Date(it.due_at).toLocaleDateString() })}
          </span>
        )}
      </td>
      <td className="py-2.5 pl-3 text-right text-[12px] whitespace-nowrap text-muted">
        <span className="approval-caption">{t("stalled.col.since")}</span>
        {ago(it.requested_at)}
      </td>
    </tr>
  );
}

/**
 * Richiamo in «Da fare» per chi amministra un iter: quante approvazioni sono ferme, con il collegamento
 * all'elenco. Il menu resta corto (menu-snello): la pagina si apre da qui. Niente di fermo, niente richiamo.
 */
export function useStalledApprovals(): number {
  const open = useQuery({ queryKey: ["approvals", "open"], queryFn: approvalsApi.open });
  return (open.data?.items ?? []).filter((x) => x.why !== "waiting").length;
}

export function StalledApprovalsNote() {
  const t = useT();
  const stuck = useStalledApprovals();
  if (stuck === 0) return null;
  return (
    <p className="m-0 text-[13px]" data-testid="ferme-richiamo">
      <Link to="/approvals/stalled" className="font-semibold text-fg">
        {t("stalled.note", { count: stuck })}
      </Link>
      <span className="text-muted"> · {t("stalled.note.hint", { count: stuck })}</span>
    </p>
  );
}

export function StalledApprovals() {
  const t = useT();
  const open = useQuery({ queryKey: ["approvals", "open"], queryFn: approvalsApi.open });
  const items = open.data?.items ?? [];
  const [why, setWhy] = useState<OpenApproval["why"] | "all">("all");
  const [term, setTerm] = useState("");
  const needle = term.trim().toLowerCase();
  const matches = items.filter(
    (x) =>
      !needle || [x.element_key, x.title, x.stage, x.waiting, x.requested_by].join(" ").toLowerCase().includes(needle),
  );
  const shown = matches.filter((it) => why === "all" || it.why === why);
  const stuck = items.filter((x) => x.why !== "waiting").length;
  return (
    <>
      <PageHeader path={t("stalled.path")} title={t("stalled.title")} aiuto={t("stalled.intro")} />
      <div className="flex flex-col gap-3 px-4 pb-8 md:px-7">
        <ErrorNote error={open.error} />
        {items.length > 0 && (
          <p className="m-0 text-[13px] font-semibold" data-testid="ferme-conteggio">
            {t("stalled.count", { count: stuck, all: items.length })}
          </p>
        )}
        {items.length > 0 && (
          <div
            className="approval-filter flex flex-wrap items-center gap-2"
            role="group"
            aria-label={t("stalled.filters")}
          >
            <input
              type="search"
              value={term}
              onChange={(e) => setTerm(e.target.value)}
              placeholder={t("stalled.search")}
              aria-label={t("stalled.search")}
              className="field min-w-0 w-full sm:w-80"
            />
            {(["all", "nobody", "overdue", "waiting"] as const).map((code) => (
              <button
                key={code}
                type="button"
                className={why === code ? "btn btn-primary" : "btn"}
                aria-pressed={why === code}
                onClick={() => setWhy(code)}
              >
                {code === "all" ? t("stalled.all") : t(`stalled.why.${code}`)} ·{" "}
                {code === "all" ? matches.length : matches.filter((it) => it.why === code).length}
              </button>
            ))}
            {(term || why !== "all") && (
              <button
                className="btn btn-quiet"
                onClick={() => {
                  setTerm("");
                  setWhy("all");
                }}
              >
                {t("stalled.clear")}
              </button>
            )}
          </div>
        )}
        {(term || why !== "all") && (
          <span role="status" className="text-[13px] text-muted">
            {t("ux.results", { n: shown.length })}
          </span>
        )}
        <div className="overflow-x-auto">
          <table className="ux-approvals w-full border-collapse tabular">
            <thead>
              <tr className="label h-9 text-left">
                <th scope="col" className="border-b-2 border-rule pr-3">
                  ID
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {t("stalled.col.request")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {t("stalled.col.waiting")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {t("stalled.col.why")}
                </th>
                <th scope="col" className="border-b-2 border-rule pl-3 text-right">
                  {t("stalled.col.since")}
                </th>
              </tr>
            </thead>
            <tbody>
              {shown.map((it) => (
                <Row key={it.request_id} it={it} />
              ))}
              {!open.isPending && !open.error && shown.length === 0 && (
                <tr>
                  <td colSpan={5} className="py-8 text-muted">
                    {t(items.length ? "stalled.noMatch" : "stalled.empty")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>
    </>
  );
}
