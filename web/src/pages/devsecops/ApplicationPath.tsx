import { DependencyPath as OperationalPath } from "./Presidio";
// La scheda di un'applicazione (/devsecops/applications/$key), tutta in una pagina: com'è messa e che cosa fare
// (pages/fleet), che cosa gira in ogni ambiente e a che punto è ogni ramo (InstallationsStatus.tsx), le versioni, i dati
// del catalogo. Chiuse, le tappe dal ramo alla produzione con i nomi della sua pipeline
// (internal/modules/devsecops/metrics/journey.go). Si apre dal nome dell'applicazione in tutti i pannelli.
import { useMe } from "../../shell";
import { reads } from "../../lib/reads";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { panelsApi, type DependencyPath, type Tappa } from "../../api/panelsApi";
import { ErrorNote, Loading } from "../../components/ui";
import { Cella } from "./Environments";
import { DoIntervention, interventionDetail, interventionTitle } from "./Interventions";
import { Mono, Panel, Sezione, giorno, quando } from "./parts";
import { ApplicationStatus } from "./InstallationsStatus";
import { Difference, PipelineOutcome, nomeProvider } from "./Development";
import { ApplicationVersions } from "./Installations";
import { useFleet } from "../fleet/data";
import { Asked, Belongs, Facts, Todo } from "../fleet/Overview";
import { About } from "../fleet/About";
import { ExternalsOfApplication, useExternalsOf } from "../externals/OfApplication";
import { DecisionToast, useDecisions } from "../posture/useDecisions";
import { environmentName, needsProductionLabel } from "../../components/environments";

const TIPO: Record<Tappa["kind"], () => string> = {
  branch: () => tr("panels.per.ramo"),
  environment: () => tr("panels.per.ambiente"),
  approval: () => tr("panels.per.approvazione"),
  release: () => tr("panels.per.versione"),
};

function UnaTappa({ t }: { t: Tappa }) {
  return (
    <li className="tappa" data-tono={t.tone} data-testid={`tappa-${t.name}`}>
      <span className="text-[13px] text-muted">
        {t.production && !(t.kind === "environment" && !needsProductionLabel(t.name, true))
          ? tr("panels.env.produzione")
          : TIPO[t.kind]()}
      </span>
      <h3 className={t.kind === "branch" ? "font-mono" : ""}>
        {t.kind === "environment" ? environmentName(t.name) : t.name}
      </h3>
      {t.kind === "branch" ? (
        t.branch ? (
          <>
            <span>
              <PipelineOutcome p={t.branch.pipeline} />
            </span>
            <span className="text-[13.5px]">
              <Difference v={t.branch.vulns} />
            </span>
            <span className="text-[13px] text-muted">
              {tr("panels.per.last_job", { quando: quando(t.branch.last_at) })}
            </span>
          </>
        ) : (
          <span className="text-muted">{tr("panels.per.no_signal")}</span>
        )
      ) : t.kind === "environment" ? (
        t.cell ? (
          <Cella c={t.cell} />
        ) : (
          <span className="text-muted">{tr("panels.env.does_not_run")}</span>
        )
      ) : (
        <>
          {t.version && <Mono>{t.version}</Mono>}
          <span className={t.waiting ? "font-semibold text-flag" : "text-muted"}>
            {t.waiting
              ? t.at
                ? tr("panels.per.pending_since", { day: giorno(t.at) })
                : tr("panels.per.pending")
              : t.at
                ? giorno(t.at)
                : tr("panels.per.nothing_pending")}
          </span>
        </>
      )}
    </li>
  );
}

function Componente({ p, solo }: { p: DependencyPath; solo: boolean }) {
  const chi = [
    p.team ? tr("panels.per.responsabile", { name: p.team }) : "",
    p.supplier ?? "",
    p.origin === "third_party" ? tr("environments.origine.third_party_etichetta") : "",
    p.provider ? nomeProvider(p.provider) : "",
  ]
    .filter(Boolean)
    .join(", ");
  return (
    <Sezione
      title={solo ? tr("panels.per.its") : p.service}
      note={
        <>
          {chi}
          {p.repository && (
            <>
              {chi && ", "}
              <Mono>{p.repository}</Mono>
            </>
          )}
        </>
      }
      testid={`percorso-${p.service}`}
    >
      {p.stages.length === 0 ? (
        <p className="mt-4 mb-0 text-muted">
          {tr("panels.per.vuoto")} <Link to="/settings/links">{tr("panels.how_to_connect")}</Link>
        </p>
      ) : (
        <ol className="percorso m-0 mt-5 list-none p-0">
          {p.stages.map((t, i) => (
            <UnaTappa key={`${t.kind}${t.name}${i}`} t={t} />
          ))}
        </ol>
      )}
    </Sezione>
  );
}

/** Le sezioni della scheda che ci sono davvero, per saltarci. */
function Index({ items }: { items: [string, string][] }) {
  return (
    <nav aria-label={tr("fleet.d.sections")} className="flex flex-wrap gap-x-5 gap-y-1 border-b border-hair pb-3">
      {items.map(([id, label]) => (
        <a key={id} href={`#${id}`} className="touch-44 inline-flex items-center font-semibold">
          {label}
        </a>
      ))}
    </nav>
  );
}

export function PercorsoApplicazionePage({ application }: { application: string }) {
  const q = useQuery({
    queryKey: ["pannelli", "percorso", application],
    queryFn: () => panelsApi.percorsi(application),
  });
  // Gli interventi sono le vulnerabilità viste per rimedio: li chiede solo chi le legge (lettura per modulo).
  const canVuln = reads(useMe().data?.active_tenant?.permissions ?? [], "vuln.read");
  const fleet = useFleet(application);
  const d = useDecisions();
  const a = fleet.data?.items[0];
  const items = q.data?.items ?? [];
  const titolo = a?.application.title ?? items.find((i) => i.application)?.application ?? application;
  const connected = items.length > 0;
  const external = useExternalsOf(application);
  const sections: [string, string][] = [
    ...(a ? [["todo", tr("fleet.d.todo")] as [string, string]] : []),
    ...(connected
      ? ([
          ["places", tr("fleet.d.places")],
          ...(items.some((i) => i.branches.length > 0) ? [["branches", tr("pipelines.b.title")]] : []),
          ["releases", tr("fleet.d.releases")],
        ] as [string, string][])
      : []),
    ...(external.items.length > 0 || external.f?.adds ? [["external", tr("externals.title")] as [string, string]] : []),
    ["about", tr("fleet.d.about")],
  ];
  return (
    <Panel
      title={titolo}
      testid="percorso-applicazione"
      actions={
        <Link to="/devsecops/applications" className="btn btn-quiet no-underline">
          {tr("fleet.list.title")}
        </Link>
      }
    >
      <ErrorNote error={q.error ?? fleet.error ?? d.error} />
      {a && (
        <div className="flex flex-col gap-4">
          <Belongs a={a} />
          <Facts a={a} />
        </div>
      )}
      {q.isPending && <Loading rows={6} />}
      {q.data && <Index items={sections} />}
      {a && (
        <div id="todo" className="scroll-mt-4">
          <Todo a={a} d={d} secures={!!fleet.data?.secures} acts={!!fleet.data?.acts} />
          {canVuln && <AllFixes application={application} many={items.length > 1} />}
        </div>
      )}
      {a && <Asked application={a.application.id} d={d} />}
      {q.data && !connected && (
        <p className="m-0 max-w-[70ch] text-muted">
          {tr("panels.per.vuoto")} <Link to="/settings/links">{tr("panels.how_to_connect")}</Link>
        </p>
      )}
      {connected && (
        <div id="places" className="flex scroll-mt-4 flex-col gap-8">
          <ApplicationStatus application={application} />
          <OperationalPath application={application} />
          <details data-testid="tappe">
            <summary className="cursor-pointer font-semibold text-accent">{tr("panels.per.tappe")}</summary>
            <div className="mt-6 flex flex-col gap-10">
              {items.map((p) => (
                <Componente key={p.service_id} p={p} solo={items.length === 1} />
              ))}
            </div>
          </details>
        </div>
      )}
      {connected && (
        <div id="releases" className="scroll-mt-4">
          <ApplicationVersions application={application} manyServices={items.length > 1} />
        </div>
      )}
      {q.data && (
        <div id="external" className="scroll-mt-4">
          <ExternalsOfApplication application={application} id={a?.application.id ?? application} />
        </div>
      )}
      <div id="about" className="scroll-mt-4">
        <About application={application} a={a} />
      </div>
      <DecisionToast d={d} />
    </Panel>
  );
}

/** Ogni correzione, anche quelle meno gravi, parte per parte. Chiuse: la sezione sopra dice già da dove partire. */
function AllFixes({ application, many }: { application: string; many: boolean }) {
  const v = useQuery({
    queryKey: ["pannelli", "interventi", "app", application],
    queryFn: () => panelsApi.interventi({ application }),
  });
  const list = (v.data?.items ?? []).filter((i) => i.state !== "nofix");
  if (list.length === 0) return <ErrorNote error={v.error} />;
  return (
    <details className="pt-3" data-testid="all-fixes">
      <summary className="cursor-pointer font-semibold text-accent">
        {tr("fleet.d.all", { count: list.length })}
      </summary>
      <p className="mt-2 mb-0 text-muted">{tr("fleet.d.allNote")}</p>
      <ul className="m-0 list-none p-0">
        {list.map((i) => (
          <li
            key={i.id}
            className="grid grid-cols-1 items-center gap-x-6 gap-y-1.5 border-b border-hair py-3 md:grid-cols-[minmax(0,1.3fr)_minmax(0,2fr)_190px]"
          >
            <span className="min-w-0">
              <b className="[overflow-wrap:anywhere]">{interventionTitle(i)}</b>
              {many && <span className="block text-[13px] text-muted">{i.service}</span>}
            </span>
            <span className="min-w-0">
              {tr(i.state === "decided" ? "panels.per.decided" : "panels.per.chiude", { count: i.count })}{" "}
              <span className="text-muted">{interventionDetail(i)}</span>
            </span>
            <span className="md:text-right">
              <DoIntervention i={i} />
            </span>
          </li>
        ))}
      </ul>
    </details>
  );
}
