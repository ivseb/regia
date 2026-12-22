// Il progetto nel dettaglio della richiesta del portale (giro demand → progetto). Chi segue la richiesta dal portale
// non apre il progetto: qui legge a che punto è, con i numeri della Panoramica. Sola lettura, senza importi (il budget
// lo vede sulla richiesta) e senza nomi oltre a chi coordina.
import { RAG_LABEL, type PortalRequest } from "../../api/reportApi";
import { SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { usePortalPhase } from "./PortalForm";
import { RagMark } from "../demand/StatusReports";
import { Markdown } from "../../components/markdown";
import { currentPhase } from "../projects/currentStage";

const closed = (category: string) => category === "done" || category === "cancelled";

/** Chi coordina, una voce per persona o gruppo: chi ha più ruoli li ha tutti accanto al nome, senza ripeterlo. */
function coordinators(list: { name: string; role: string }[]): { name: string; roles: string }[] {
  const by = new Map<string, string[]>();
  for (const c of list) {
    const roles = by.get(c.name) ?? [];
    if (c.role !== c.name && !roles.includes(c.role)) roles.push(c.role);
    by.set(c.name, roles);
  }
  return [...by].map(([name, roles]) => ({ name, roles: roles.join(", ") }));
}

export function PortalProjectView({ r }: { r: PortalRequest }) {
  const t = useT();
  const phaseName = usePortalPhase();
  const p = r.project?.progress;
  // A richiesta e progetto conclusi resta «Cosa è stato consegnato»: l'avanzamento non dice più niente.
  if (!p || (closed(r.category) && closed(p.state_category))) return null;
  const phases = [...p.phases].sort((a, b) => a.ordinal - b.ordinal);
  const cur = currentPhase(phases);
  const rep = r.project?.report;
  const pct = Math.round(p.progress);
  const row = "grid grid-cols-[minmax(0,140px)_minmax(0,1fr)] gap-2 border-b border-hair py-1.5";
  return (
    <section className="flex flex-col gap-2" aria-label={t("portal.progetto.title")} data-testid="portale-progetto">
      <SectionTitle>{t("portal.progetto.title")}</SectionTitle>
      <dl className="m-0 flex max-w-2xl flex-col text-[14px]">
        <div className={row}>
          <dt className="text-muted">{t("portal.progetto.project")}</dt>
          <dd className="m-0 break-words">
            <span className="font-mono text-[12.5px]">{p.key}</span> {p.title}
          </dd>
        </div>
        <div className={row}>
          <dt className="text-muted">{t("portal.progetto.state")}</dt>
          <dd className="m-0 break-words font-semibold" data-testid="portale-progetto-stato">
            {phaseName(p.state)}
          </dd>
        </div>
        {phases.length > 0 && (
          <div className={row}>
            <dt className="text-muted">{t("portal.progetto.phase")}</dt>
            <dd className="m-0 break-words" data-testid="portale-progetto-fase">
              {cur
                ? t("portal.progetto.phaseOf", { name: cur.name, n: phases.indexOf(cur) + 1, total: phases.length })
                : t("portal.progetto.phaseDone")}
            </dd>
          </div>
        )}
        <div className={row}>
          <dt className="text-muted">{t("portal.progetto.progress")}</dt>
          {p.planned ? (
            <dd className="m-0 flex flex-wrap items-center gap-x-3 gap-y-1" data-testid="portale-progetto-avanzamento">
              <span className="font-mono tabular">{t("portal.progetto.percent", { pct })}</span>
              <span aria-hidden="true" className="h-1.5 w-32 max-w-full bg-hair">
                <span className="block h-full bg-fg" style={{ width: `${Math.min(100, Math.max(0, pct))}%` }} />
              </span>
            </dd>
          ) : (
            <dd className="m-0 text-muted" data-testid="portale-progetto-avanzamento">
              {t("portal.progetto.noPlan")}
            </dd>
          )}
        </div>
        {p.next_milestone && (
          <div className={row}>
            <dt className="text-muted">{t("portal.progetto.milestone")}</dt>
            <dd className="m-0 break-words" data-testid="portale-progetto-milestone">
              {p.next_milestone.date
                ? t("portal.progetto.milestoneOn", {
                    title: p.next_milestone.title,
                    date: date(p.next_milestone.date),
                  })
                : p.next_milestone.title}
            </dd>
          </div>
        )}
        {rep && (
          <div className={row}>
            <dt className="text-muted">{t("portal.progetto.report")}</dt>
            <dd className="m-0 flex flex-wrap items-center gap-x-1.5" data-testid="portale-progetto-report">
              <RagMark value={rep.overall} />
              <span>{t("portal.progetto.reportAt", { rag: RAG_LABEL[rep.overall], date: date(rep.period_end) })}</span>
              {rep.summary && (
                <div className="basis-full break-words text-[13px]" data-testid="portale-progetto-sintesi">
                  <Markdown text={rep.summary} />
                </div>
              )}
            </dd>
          </div>
        )}
        {p.coordinators.length > 0 && (
          <div className={row}>
            <dt className="text-muted">{t("portal.progetto.who")}</dt>
            <dd className="m-0 break-words">
              {/* Un gruppo che si chiama come il suo ruolo si dice una volta sola. */}
              {coordinators(p.coordinators)
                .map((c) => (c.roles ? t("portal.progetto.whoRole", { name: c.name, role: c.roles }) : c.name))
                .join(", ")}
            </dd>
          </div>
        )}
      </dl>
    </section>
  );
}
