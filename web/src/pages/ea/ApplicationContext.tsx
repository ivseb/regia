// In testa a «Codice e rilasci»: dove sta il codice dell'applicazione e che cosa gira, come lo dicono connettori e
// pipeline (repository collegati, servizi, ultimo rilascio, produzione). Quali fonti legge Discovery si sceglie qui.
import { ApplicationSources } from "./ApplicationSources";
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import { contextApi, type AppContext, type ContextRepo } from "../../api/contextApi";
import { useMe } from "../../shell";
import { moduleOn } from "../../modules";
import { SectionTitle, ago, date } from "../../components/ui";
import { tr } from "../../i18n/core";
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
  if (!c) return null;
  const rows = devsecopsRows(c, app);
  return (
    <section
      className="flex scroll-mt-4 min-w-0 flex-col gap-2"
      aria-label={tr("context.app.titolo")}
      data-testid="contesto-applicazione"
    >
      <SectionTitle
        aside={
          <Link to="/settings/links" search={{ app: app.id }} className="text-[12.5px]">
            {tr("connections.connectThis")}
          </Link>
        }
      >
        {tr("context.app.titolo")}
      </SectionTitle>
      {rows.length === 0 && <p className="m-0 text-muted">{tr("context.app.no_repository")}</p>}
      {rows.length > 0 && (
        <dl className="m-0 grid grid-cols-1 sm:grid-cols-[150px_minmax(0,1fr)]">
          {rows.map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="border-hair pt-1.5 text-muted sm:border-b sm:py-1.5">{k}</dt>
              <dd className="m-0 min-w-0 border-b border-hair pb-1.5 sm:py-1.5">{v}</dd>
            </div>
          ))}
        </dl>
      )}
      {/* Senza repository resta solo ciò che si può fare: aggiungerne uno, per chi configura le fonti. */}
      {c.repositories.length === 0 && (
        <ApplicationSources key={app.id} app={app.id}>
          {() => null}
        </ApplicationSources>
      )}
    </section>
  );
}

/** Che cosa si sa dell'applicazione: solo le righe con un valore. */
function devsecopsRows(c: AppContext, app: App): [string, ReactNode][] {
  const rows: [string, ReactNode][] = [];
  if (c.repositories.length > 0)
    rows.push([
      tr("context.app.repository"),
      <ApplicationSources key={app.id} app={app.id}>
        {(controls) => (
          <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="contesto-repository">
            {c.repositories.map((r) => (
              <RepoRow key={r.full_name} r={r}>
                {r.provider === "github" && controls(r.full_name)}
              </RepoRow>
            ))}
          </ul>
        )}
      </ApplicationSources>,
    ]);
  if (c.services.length > 0)
    rows.push([
      tr("context.app.servizi"),
      <span className="flex flex-wrap gap-x-3 gap-y-0.5">
        {c.services.map((s) => (
          <span key={s.id} className="font-mono text-[13px]">
            {s.name}
          </span>
        ))}
      </span>,
    ]);
  const r = c.last_release;
  if (r)
    rows.push([
      tr("context.app.ultimo_rilascio"),
      <Link to="/releases/$id" params={{ id: r.id }} data-testid="contesto-ultimo-rilascio">
        {r.environment
          ? tr("context.app.release_value", {
              servizio: r.service,
              versione: r.version,
              ambiente: environmentName(r.environment),
              quando: date(r.at),
            })
          : `${r.service} ${r.version} · ${tr("environments.pubblicata.breve")} · ${date(r.at)}`}
      </Link>,
    ]);
  if (c.production.length > 0)
    rows.push([
      tr("context.app.produzione"),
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
      </span>,
    ]);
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
      {r.description.trim() && <span className="text-[12.5px] text-muted">{r.description.trim()}</span>}
      {children}
    </li>
  );
}
