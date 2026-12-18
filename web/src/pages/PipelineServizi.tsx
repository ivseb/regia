// «Pipeline dei servizi» nella scheda produzione di un'applicazione: per ogni servizio i workflow
// che ha (nome, file, stato, eventi che lo avviano, job) e gli ultimi esiti dei controlli che le
// pipeline hanno riportato, con il link all'esecuzione. Dove l'elenco dei workflow non si legge lo
// dice, con il motivo.
import { useQuery } from "@tanstack/react-query";
import { contestoApi, type ObservedCheck, type ServicePipelines, type WorkflowView } from "../contestoApi";
import { tr } from "../i18n/core";
import { ErrorNote, Loading, SectionTitle, ago } from "../ui";

const OUTCOME_TONE: Record<string, string> = {
  passed: "text-ok",
  failed: "font-semibold text-danger",
  skipped: "text-muted",
  not_run: "text-muted",
};

export function ServicePipelinesSection({ refKey }: { refKey: string }) {
  const q = useQuery({ queryKey: ["dso-pipelines", refKey], queryFn: () => contestoApi.pipelines(refKey) });
  if (q.isPending) return <Loading className="m-0 text-muted" />;
  if (!q.data) return <ErrorNote error={q.error} />;
  const services = q.data.services;
  if (services.length === 0) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-3"
      aria-label={tr("contesto.pipeline.titolo")}
      data-testid="pipeline-servizi"
    >
      <SectionTitle>{tr("contesto.pipeline.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("contesto.pipeline.aiuto")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {services.map((s) => (
          <ServiceBlock key={s.id} s={s} />
        ))}
      </ul>
    </section>
  );
}

function ServiceBlock({ s }: { s: ServicePipelines }) {
  return (
    <li className="flex min-w-0 flex-col gap-2 border-t border-hair py-3" data-testid="pipeline-servizio">
      <span className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
        <span className="font-medium">{s.name}</span>
        {s.repository && <span className="break-all font-mono text-[12px] text-muted">{s.repository}</span>}
      </span>
      <div className="flex min-w-0 flex-col gap-1">
        <span className="label">{tr("contesto.pipeline.workflow")}</span>
        <Workflows s={s} />
      </div>
      <div className="flex min-w-0 flex-col gap-1">
        <span className="label">{tr("contesto.pipeline.esiti")}</span>
        <Checks checks={s.checks} runs={s.runs} />
      </div>
    </li>
  );
}

function Workflows({ s }: { s: ServicePipelines }) {
  if (s.workflows_status === "unreadable") {
    return (
      <p className="m-0 text-[13px] text-flag" data-testid="workflow-non-leggibili">
        {tr("contesto.pipeline.non_leggibili")}{" "}
        <span className="text-muted">
          {s.workflows_reason === "not_found"
            ? tr("contesto.pipeline.non_leggibili_repo")
            : tr("contesto.pipeline.non_leggibili_permesso")}
        </span>
      </p>
    );
  }
  if (s.workflows_status === "unknown")
    return <p className="m-0 text-[13px] text-muted">{tr("contesto.pipeline.non_letti")}</p>;
  if (s.workflows.length === 0)
    return <p className="m-0 text-[13px] text-muted">{tr("contesto.pipeline.nessun_workflow")}</p>;
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {s.workflows.map((w) => (
        <WorkflowRow key={w.path + w.name} w={w} />
      ))}
    </ul>
  );
}

function WorkflowRow({ w }: { w: WorkflowView }) {
  const off = w.state !== "active" && w.state !== "";
  return (
    <li className="flex min-w-0 flex-col gap-0.5 border-b border-hair py-1.5 text-[13.5px]" data-testid="workflow">
      <span className="flex flex-wrap items-baseline gap-x-2">
        {w.url ? (
          <a href={w.url} target="_blank" rel="noopener noreferrer" className="font-medium">
            {w.name}
          </a>
        ) : (
          <span className="font-medium">{w.name}</span>
        )}
        {w.path && <span className="break-all font-mono text-[12px] text-muted">{w.path}</span>}
        {off && (
          <span className="border border-fg px-1 text-[11px] font-semibold">{tr("contesto.pipeline.disattivato")}</span>
        )}
      </span>
      {w.triggers.length > 0 && (
        <span className="text-[12.5px]">
          <span className="text-muted">{tr("contesto.pipeline.si_avvia")}</span>{" "}
          <span className="font-mono">{w.triggers.join(", ")}</span>
        </span>
      )}
      {w.jobs.length > 0 && (
        <span className="text-[12.5px]">
          <span className="text-muted">{tr("contesto.pipeline.job")}</span> {w.jobs.join(" · ")}
        </span>
      )}
      {w.triggers.length === 0 && w.jobs.length === 0 && (
        <span className="text-[12px] text-muted">{tr("contesto.pipeline.senza_dettagli")}</span>
      )}
    </li>
  );
}

function Checks({ checks, runs }: { checks: ObservedCheck[]; runs: number }) {
  if (checks.length === 0) return <p className="m-0 text-[13px] text-muted">{tr("contesto.pipeline.nessun_esito")}</p>;
  return (
    <>
      <ul className="m-0 flex list-none flex-col p-0">
        {checks.map((c) => {
          const link = c.url || c.run_url;
          const outcome = ["passed", "failed", "skipped", "not_run"].includes(c.outcome) ? c.outcome : "not_run";
          return (
            <li
              key={c.name}
              className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1 text-[13.5px]"
              data-testid="esito-controllo"
            >
              <span className="min-w-[120px] font-medium">{c.name}</span>
              <span className={OUTCOME_TONE[outcome]}>
                {tr(`aderenza.osservata.esito.${outcome}` as "aderenza.osservata.esito.passed")}
              </span>
              <span className="text-[12px] text-muted tabular">{ago(c.at)}</span>
              {link && (
                <a href={link} target="_blank" rel="noopener noreferrer" className="text-[12.5px]">
                  {tr("aderenza.osservata.apri_esecuzione")}
                </a>
              )}
            </li>
          );
        })}
      </ul>
      <p className="m-0 text-[12px] text-muted">{tr("aderenza.osservata.esecuzioni", { count: runs })}</p>
    </>
  );
}
