// Sezione «Contesto» della scheda di un'applicazione: in un colpo d'occhio cosa è, di chi è, dove
// sta il codice e cosa gira. Raccoglie ciò che Regia già sa (descrizione, team, criticità e dati
// dell'applicazione; repository collegati, servizi, ultimo rilascio, produzione e vulnerabilità
// aperte dai connettori e dalle pipeline). La scelta delle fonti si gestisce nella scheda.
import { ApplicationSources } from "./ApplicationSources";
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import { contextApi, type AppContext, type ContextRepo } from "../../api/contextApi";
import { useMe } from "../../shell";
import { moduleOn } from "../../modules";
import { Criticality, SectionTitle, ago, date } from "../../components/ui";
import { tr } from "../../i18n/core";
import { dataText } from "./ApplicationData";
import { environmentName } from "../../components/environments";

type App = NonNullable<ElementDetail["application"]>;

export function ApplicationContext({ app }: { app: App }) {
  const me = useMe().data;
  const dso = moduleOn(me, "devsecops");
  const q = useQuery({
    queryKey: ["app-context", app.key || app.id],
    queryFn: () => contextApi.context(app.key || app.id),
    enabled: dso,
    retry: false,
  });
  const c = q.data;
  const rows: [string, ReactNode][] = [
    [
      tr("context.app.descrizione"),
      app.description?.trim() ? (
        app.description
      ) : (
        <span className="text-muted">{tr("context.app.no_description")}</span>
      ),
    ],
    [tr("context.app.team"), app.team ?? <span className="text-muted">{tr("context.app.no_team")}</span>],
    [
      tr("context.app.criticita"),
      <Criticality key="crit" value={app.criticality} critical={app.supports_critical_function} />,
    ],
    [tr("context.app.dati"), dataText(app)],
  ];
  if (c) rows.push(...devsecopsRows(c, app));
  return (
    <section
      className="flex scroll-mt-4 min-w-0 flex-col gap-2"
      aria-label={tr("context.app.titolo")}
      data-testid="contesto-applicazione"
    >
      <SectionTitle>{tr("context.app.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("context.app.aiuto")}</p>
      <dl className="m-0 grid grid-cols-1 sm:grid-cols-[150px_minmax(0,1fr)]">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="border-hair pt-1.5 text-muted sm:border-b sm:py-1.5">{k}</dt>
            <dd className="m-0 min-w-0 border-b border-hair pb-1.5 sm:py-1.5">{v}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

function devsecopsRows(c: AppContext, app: App): [string, ReactNode][] {
  const key = app.key || app.id;
  const rows: [string, ReactNode][] = [];
  rows.push([
    tr("context.app.repository"),
    <ApplicationSources key={app.id} app={app.id}>
      {(controls) => (
        <>
          {c.repositories.length === 0 ? (
            <span className="text-muted">{tr("context.app.no_repository")}</span>
          ) : (
            <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="contesto-repository">
              {c.repositories.map((r) => (
                <RepoRow key={r.full_name} r={r}>
                  {r.provider === "github" && controls(r.full_name)}
                </RepoRow>
              ))}
            </ul>
          )}
        </>
      )}
    </ApplicationSources>,
  ]);
  rows.push([
    tr("context.app.servizi"),
    c.services.length === 0 ? (
      <span className="text-muted">{tr("context.app.no_services")}</span>
    ) : (
      <span className="flex flex-wrap gap-x-3 gap-y-0.5">
        {c.services.map((s) => (
          <span key={s.id} className="font-mono text-[13px]">
            {s.name}
          </span>
        ))}
      </span>
    ),
  ]);
  const r = c.last_release;
  rows.push([
    tr("context.app.ultimo_rilascio"),
    r ? (
      <Link to="/releases/$id" params={{ id: r.id }} data-testid="contesto-ultimo-rilascio">
        {r.environment
          ? tr("context.app.release_value", {
              servizio: r.service,
              versione: r.version,
              ambiente: environmentName(r.environment),
              quando: date(r.at),
            })
          : `${r.service} ${r.version} · ${tr("environments.pubblicata.breve")} · ${date(r.at)}`}
      </Link>
    ) : (
      <span className="text-muted">{tr("context.app.no_release")}</span>
    ),
  ]);
  rows.push([
    tr("context.app.produzione"),
    c.production.length === 0 ? (
      <span className="text-muted">{tr("context.app.no_production")}</span>
    ) : (
      <span className="flex flex-col gap-0.5" data-testid="contesto-produzione">
        {c.production.map((p) => (
          <span key={p.service + p.environment}>
            {tr("context.app.production_value", {
              servizio: p.service,
              versione: p.version,
              ambiente: environmentName(p.environment),
              quando: ago(p.since),
            })}
          </span>
        ))}
        <Link to="/e/$key" params={{ key }} search={{ tab: "production" }} className="text-[12.5px]">
          {tr("context.app.see_production")}
        </Link>
      </span>
    ),
  ]);
  if (c.services.length > 0 || c.vulns.critical > 0 || c.vulns.high > 0) {
    const none = c.vulns.critical === 0 && c.vulns.high === 0;
    rows.push([
      tr("context.app.vulnerabilita"),
      <span key="v" className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5" data-testid="contesto-vulnerabilita">
        {none ? (
          <span className="text-muted">{tr("context.app.vuln_nessuna")}</span>
        ) : (
          <>
            <span className={c.vulns.critical ? "font-semibold text-danger" : "text-muted"}>
              {tr("context.app.vuln_critiche", { count: c.vulns.critical })}
            </span>
            <span className={c.vulns.high ? "font-semibold" : "text-muted"}>
              {tr("context.app.vuln_alte", { count: c.vulns.high })}
            </span>
          </>
        )}
        <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: app.name }} className="text-[12.5px]">
          {tr("context.app.vuln_vedi")}
        </Link>
      </span>,
    ]);
  }
  return rows;
}

function RepoRow({ r, children }: { r: ContextRepo; children: ReactNode }) {
  return (
    <li className="flex min-w-0 flex-col gap-0.5">
      <span className="flex flex-wrap items-baseline gap-x-2">
        {r.url ? (
          <a href={r.url} target="_blank" rel="noopener noreferrer" className="break-all font-mono text-[13px]">
            {r.full_name}
          </a>
        ) : (
          <span className="break-all font-mono text-[13px]">{r.full_name}</span>
        )}
        {r.default_branch && (
          <span className="text-[12px] text-muted">{tr("context.app.ramo", { ramo: r.default_branch })}</span>
        )}
        {r.private && <span className="text-[11px] text-muted">{tr("context.app.private")}</span>}
        {r.archived && (
          <span className="border border-fg px-1 text-[11px] font-semibold">{tr("context.app.archiviato")}</span>
        )}
      </span>
      <span className="text-[12.5px] text-muted">{r.description.trim() || tr("context.app.no_repo_description")}</span>
      {children}
    </li>
  );
}
