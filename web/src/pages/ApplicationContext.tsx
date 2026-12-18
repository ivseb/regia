// Sezione «Contesto» della scheda di un'applicazione: in un colpo d'occhio cosa è, di chi è, dove
// sta il codice e cosa gira. Raccoglie ciò che Regia già sa (descrizione, team, criticità e dati
// dell'applicazione; repository collegati, servizi, ultimo rilascio, produzione e vulnerabilità
// aperte dai connettori e dalle pipeline), senza campi da compilare a mano.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail } from "../api";
import { contestoApi, type AppContext, type ContextRepo } from "../contextApi";
import { useMe } from "../shell";
import { moduleOn } from "../modules";
import { Criticality, SectionTitle, ago, date } from "../ui";
import { tr } from "../i18n/core";
import { dataText } from "./ApplicationData";
import { nomeAmbiente } from "../environments";

type App = NonNullable<ElementDetail["application"]>;

export function ApplicationContext({ app }: { app: App }) {
  const me = useMe().data;
  const dso = moduleOn(me, "devsecops");
  const q = useQuery({
    queryKey: ["app-context", app.key || app.id],
    queryFn: () => contestoApi.context(app.key || app.id),
    enabled: dso,
    retry: false,
  });
  const c = q.data;
  const rows: [string, ReactNode][] = [
    [
      tr("contesto.app.descrizione"),
      app.description?.trim() ? (
        app.description
      ) : (
        <span className="text-muted">{tr("contesto.app.senza_descrizione")}</span>
      ),
    ],
    [tr("contesto.app.team"), app.team ?? <span className="text-muted">{tr("contesto.app.senza_team")}</span>],
    [
      tr("contesto.app.criticita"),
      <Criticality key="crit" value={app.criticality} critical={app.supports_critical_function} />,
    ],
    [tr("contesto.app.dati"), dataText(app)],
  ];
  if (c) rows.push(...devsecopsRows(c, app));
  return (
    <section
      className="flex scroll-mt-4 min-w-0 flex-col gap-2"
      aria-label={tr("contesto.app.titolo")}
      data-testid="contesto-applicazione"
    >
      <SectionTitle>{tr("contesto.app.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("contesto.app.aiuto")}</p>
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
    tr("contesto.app.repository"),
    c.repositories.length === 0 ? (
      <span className="text-muted">{tr("contesto.app.senza_repository")}</span>
    ) : (
      <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="contesto-repository">
        {c.repositories.map((r) => (
          <RepoRow key={r.full_name} r={r} />
        ))}
      </ul>
    ),
  ]);
  rows.push([
    tr("contesto.app.servizi"),
    c.services.length === 0 ? (
      <span className="text-muted">{tr("contesto.app.senza_servizi")}</span>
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
    tr("contesto.app.ultimo_rilascio"),
    r ? (
      <Link to="/rilasci/$id" params={{ id: r.id }} data-testid="contesto-ultimo-rilascio">
        {r.environment
          ? tr("contesto.app.rilascio_valore", {
              servizio: r.service,
              versione: r.version,
              ambiente: nomeAmbiente(r.environment),
              quando: date(r.at),
            })
          : `${r.service} ${r.version} · ${tr("ambienti.pubblicata.breve")} · ${date(r.at)}`}
      </Link>
    ) : (
      <span className="text-muted">{tr("contesto.app.senza_rilascio")}</span>
    ),
  ]);
  rows.push([
    tr("contesto.app.produzione"),
    c.production.length === 0 ? (
      <span className="text-muted">{tr("contesto.app.senza_produzione")}</span>
    ) : (
      <span className="flex flex-col gap-0.5" data-testid="contesto-produzione">
        {c.production.map((p) => (
          <span key={p.service + p.environment}>
            {tr("contesto.app.produzione_valore", {
              servizio: p.service,
              versione: p.version,
              ambiente: nomeAmbiente(p.environment),
              quando: ago(p.since),
            })}
          </span>
        ))}
        <Link to="/e/$key" params={{ key }} search={{ scheda: "produzione" }} className="text-[12.5px]">
          {tr("contesto.app.vedi_produzione")}
        </Link>
      </span>
    ),
  ]);
  if (c.services.length > 0) {
    const none = c.vulns.critical === 0 && c.vulns.high === 0;
    rows.push([
      tr("contesto.app.vulnerabilita"),
      <span key="v" className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5" data-testid="contesto-vulnerabilita">
        {none ? (
          <span className="text-muted">{tr("contesto.app.vuln_nessuna")}</span>
        ) : (
          <>
            <span className={c.vulns.critical ? "font-semibold text-danger" : "text-muted"}>
              {tr("contesto.app.vuln_critiche", { count: c.vulns.critical })}
            </span>
            <span className={c.vulns.high ? "font-semibold" : "text-muted"}>
              {tr("contesto.app.vuln_alte", { count: c.vulns.high })}
            </span>
          </>
        )}
        <Link to="/devsecops/vulnerabilita" search={{ vista: "elenco", q: app.name }} className="text-[12.5px]">
          {tr("contesto.app.vuln_vedi")}
        </Link>
      </span>,
    ]);
  }
  return rows;
}

function RepoRow({ r }: { r: ContextRepo }) {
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
        <span className="text-[12px] text-muted">{tr("contesto.app.ramo", { ramo: r.default_branch })}</span>
        {r.private && <span className="text-[11px] text-muted">{tr("contesto.app.privato")}</span>}
        {r.archived && (
          <span className="border border-fg px-1 text-[11px] font-semibold">{tr("contesto.app.archiviato")}</span>
        )}
      </span>
      <span className="text-[12.5px] text-muted">
        {r.description.trim() || tr("contesto.app.senza_descrizione_repo")}
      </span>
    </li>
  );
}
