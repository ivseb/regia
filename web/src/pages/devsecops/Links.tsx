import { useFilteredPages } from "../../components/Pages";
// Configurazione → Collegamenti (/settings/links): che cosa la pipeline racconta a Regia, con un
// esempio per ogni evento, come si collega, che cosa arriva oggi da ogni applicazione (GET /devsecops/signals)
// e quali azioni Regia può chiedere ai repository. Ciò che non arriva si vede come mancante, mai come a posto.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { crumbs } from "../../lib/crumbs";
import { tr, type Key } from "../../i18n/core";
import { SEGNALI, panelsApi, type Signal } from "../../api/panelsApi";
import { PipelineGuide } from "./PipelineGuide";
import { cveOnly } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { OP_KINDS, type OpKind } from "../vulnerabilities/vulnOps";
import { Dialog } from "../../components/work-ui";
import { Mono, ServiceName, Sezione, giorno } from "./parts";
import { nomeProvider } from "./Development";

type Event = { id: string; quando: Key; turnsOn: Key; nota: Key; path: string; command?: string; corpo?: object };

const svc = (name: string) => ({ name });
/** Gli eventi, nell'ordine in cui succedono. I nomi negli esempi sono inventati. */
const EVENTI: Event[] = [
  {
    id: "branches",
    quando: "panels.col.ev.branches",
    turnsOn: "panels.sviluppo",
    nota: "panels.col.ev.branches.nota",
    path: "branches",
    command: "regia-ci branch",
    // i18n-ok: dati d'esempio.
    corpo: {
      service: svc("web-spedizioni"),
      items: [
        {
          ref: "feature/ritiro-serale",
          kind: "pull_request",
          number: 214,
          title: "Ritiro serale",
          target: "develop",
          state: "open",
          origin: "person",
          ahead: 12,
          at: "2026-12-07T15:40:00Z",
        },
      ],
    },
  },
  {
    id: "check-runs",
    quando: "panels.col.ev.checks",
    turnsOn: "panels.sviluppo",
    nota: "panels.col.ev.checks.nota",
    path: "check-runs",
    command: "regia-ci check --name prove --outcome passed",
    corpo: {
      service: svc("api-spedizioni"),
      commit: "9c41d7e",
      ref: "develop",
      run_id: "1832",
      status: "running",
      checks: [{ name: "prove", stage: "Prove", mode: "block", outcome: "passed" }],
    },
  },
  {
    id: "vuln-reports",
    quando: "panels.col.ev.vulns",
    turnsOn: "panels.vulnerabilita",
    nota: "panels.col.ev.vulns.nota",
    path: "vuln-reports",
    command: "regia-ci scan --image IMMAGINE --branch develop",
    corpo: {
      service: svc("api-spedizioni"),
      branch: "renovate/libreria-token-5",
      commit: "77ab012",
      scanner: "grype",
      scanned_at: "2026-12-07T15:44:00Z",
      vulnerabilities: [],
    },
  },
  {
    id: "findings",
    quando: "panels.col.ev.findings",
    turnsOn: "panels.vulnerabilita",
    nota: "panels.col.ev.findings.nota",
    path: "findings",
    command: "regia-ci findings --category secret --file risultati.sarif",
    corpo: {
      service: svc("app-corrieri"),
      category: "secret",
      branch: "main",
      scanned_at: "2026-12-07T06:00:00Z",
      report: { version: "2.1.0", runs: [] },
    },
  },
  {
    id: "dependency-updates",
    quando: "panels.col.ev.updates",
    turnsOn: "panels.sviluppo",
    nota: "panels.col.ev.updates.nota",
    path: "dependency-updates",
    command: "regia-ci updates --file aggiornamenti.json",
    corpo: {
      service: svc("web-spedizioni"),
      engine: "renovate",
      updates: [
        {
          ref: "renovate/vite-8",
          update_type: "major",
          state: "open",
          packages: [{ name: "vite", from: "7.3.0", to: "8.4.0" }],
        },
      ],
    },
  },
  {
    id: "releases",
    quando: "panels.col.ev.releases",
    turnsOn: "panels.rilasci",
    nota: "panels.col.ev.releases.nota",
    path: "releases",
    command: "regia-ci release --version-id 1.8.0 --state candidate",
    corpo: {
      service: svc("motore-tariffe"),
      version: "1.8.0",
      state: "candidate",
      change_number: "TMP-318",
      change_title: "Tariffe di Natale",
      change_provisional: true,
      at: "2026-12-07T10:00:00Z",
    },
  },
  {
    id: "deployments",
    quando: "panels.col.ev.deployments",
    turnsOn: "panels.ambienti",
    nota: "panels.col.ev.deployments.nota",
    path: "deployments",
    command: "regia-ci deploy --environment produzione-estero --status waiting",
    corpo: {
      service: svc("portale-partner"),
      environment: "produzione-estero",
      version: "5.2.0",
      status: "waiting",
      source: "gitops",
      external_ref: "portale-partner/produzione-estero/5.2.0",
      at: "2026-12-05T16:20:00Z",
    },
  },
  {
    id: "junit",
    quando: "panels.col.ev.junit",
    turnsOn: "panels.rilasci",
    nota: "panels.col.ev.junit.nota",
    path: "",
    command: "regia-ci junit --file junit.xml",
  },
  {
    id: "lifecycles",
    quando: "panels.col.ev.lifecycles",
    turnsOn: "panels.per.titolo",
    nota: "panels.col.ev.lifecycles.nota",
    path: "lifecycles",
    // i18n-ok: dati d'esempio.
    corpo: {
      service: svc("app-corrieri"),
      stages: [
        { name: "main", kind: "branch", ref: "main" },
        { name: "Prova interna", kind: "environment", ref: "prova-interna" },
        { name: "Approvazione dello store", kind: "approval" },
        { name: "Store", kind: "environment", ref: "store" },
      ],
    },
  },
];

const ESEGUE: Record<OpKind, Key> = {
  rescan: "panels.col.executes.pipeline",
  prepare_fix: "panels.col.executes.pipeline",
  renovate: "panels.col.executes.renovate",
  rerun: "panels.col.executes.ci",
  rebuild_image: "panels.col.executes.pipeline",
  close_update: "panels.col.executes.git",
  merge_update: "panels.col.executes.git",
  prepare_release: "panels.col.executes.pipeline",
  remove_environment: "panels.col.executes.pipeline",
};
const A_PARTE: OpKind[] = ["merge_update", "prepare_release"];

function OneSignal({ s }: { s: Signal }) {
  if (s.state === "none") return <span className="text-muted">{tr("panels.col.non_serve")}</span>;
  if (s.state === "missing") return <span className="font-semibold text-flag">{tr("panels.col.does_not_arrive")}</span>;
  return (
    <span className="text-ok" title={s.at ? tr("panels.col.ultimo", { day: giorno(s.at) }) : undefined}>
      {tr("panels.col.arrives")}
    </span>
  );
}

export function CollegamentiPage() {
  const focus = cveOnly(useMe().data);
  const [ev, setEv] = useState<Event | null>(null);
  const q = useQuery({ queryKey: ["pannelli", "segnali"], queryFn: () => panelsApi.segnali() });
  const items = q.data?.items ?? [];
  const slice = useFilteredPages(items, (s) => [s.service, s.application, s.application_ref, s.repository, s.provider]);
  return (
    <>
      <PageHeader
        path={crumbs("configuration", "devsecops")}
        title={tr("panels.col.titolo")}
        aiuto={tr("panels.col.intro")}
      />
      <div
        className="pannello flex max-w-[1320px] min-w-0 flex-col gap-9 px-4 pb-24 md:px-7"
        data-testid="collegamenti"
      >
        <PipelineGuide items={items} refresh={() => void q.refetch()} />
        <Sezione
          title={tr("panels.col.what_arrives")}
          note={tr("panels.col.what_arrives.nota")}
          testid="che-cosa-arriva"
        >
          <ErrorNote error={q.error} />
          {q.isPending && <Loading className="pt-4" rows={4} />}
          {q.data && items.length === 0 && <p className="mt-4 mb-0 text-muted">{tr("panels.col.vuoto")}</p>}
          {slice.controls}
          {items.length > 0 && (
            <table className="tab-schede">
              <thead>
                <tr>
                  <th scope="col" className="w-[28%]">
                    {tr("panels.col.applicazione")}
                  </th>
                  {SEGNALI.map((k) => (
                    <th key={k} scope="col">
                      {tr(`panels.col.seg.${k}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {slice.items.map((s) => (
                  <tr key={s.service_id} data-testid={`segnali-${s.service}`}>
                    <td className="intera">
                      <ServiceName name={s.service} app={s.application_ref} title={s.application} origin={s.origin} />
                      <span className="block text-[13px] text-muted">
                        {[s.provider && nomeProvider(s.provider), s.repository].filter(Boolean).join(", ")}
                      </span>
                      {s.last_seen_at && (
                        <span className="block text-[12px] text-muted">
                          {tr("adoption.real")} · {new Date(s.last_seen_at).toLocaleString()}
                        </span>
                      )}
                    </td>
                    {SEGNALI.map((k) => (
                      <td key={k} data-l={tr(`panels.col.seg.${k}`)}>
                        <OneSignal s={s[k]} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Sezione>
        <Sezione title={tr("panels.col.events")} note={tr("panels.col.events.nota")}>
          <table className="tab-schede">
            <thead>
              <tr>
                <th scope="col" className="w-[45%]">
                  {tr("panels.col.quando")}
                </th>
                <th scope="col">{tr("panels.col.evento")}</th>
                <th scope="col">{tr("panels.col.turnsOn")}</th>
                <th scope="col">
                  <span className="sr-only">{tr("panels.col.azione")}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {EVENTI.map((e) => (
                <tr key={e.id}>
                  <td className="intera">
                    <b>{tr(e.quando)}</b>
                    <span className="block text-[13.5px] text-muted">{tr(e.nota)}</span>
                  </td>
                  <td data-l={tr("panels.col.evento")}>
                    <Mono>{e.path || e.id}</Mono>
                  </td>
                  <td data-l={tr("panels.col.turnsOn")}>{tr(e.turnsOn)}</td>
                  <td className="fai">
                    <button type="button" className="btn py-1.5" onClick={() => setEv(e)}>
                      {tr("panels.col.esempio")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Sezione>
        {!focus && (
          <>
            <Sezione title={tr("panels.col.come")}>
              <div className="grid grid-cols-1 gap-x-9 gap-y-5 pt-4 md:grid-cols-3">
                <div>
                  <h3>{tr("panels.col.come.comando")}</h3>
                  <p className="mt-1 mb-0">{tr("panels.col.come.comando.t")}</p>
                </div>
                <div>
                  <h3>{tr("panels.col.come.call")}</h3>
                  <p className="mt-1 mb-0">{tr("panels.col.come.call.t")}</p>
                </div>
                <div>
                  <h3>{tr("panels.col.come.connector")}</h3>
                  <p className="mt-1 mb-0">{tr("panels.col.come.connector.t")}</p>
                </div>
              </div>
              <p className="mt-5 mb-0 flex flex-wrap gap-x-5 gap-y-1.5">
                <Link to="/devsecops/vulnerabilities/prepare">{tr("panels.col.vai.prepara")}</Link>
                <Link to="/profile">{tr("panels.col.vai.token")}</Link>
                <Link to="/settings/devsecops">{tr("panels.col.vai.ambienti")}</Link>
                <Link to="/settings/devsecops/policy">{tr("panels.col.vai.politica")}</Link>
              </p>
            </Sezione>
            <Sezione title={tr("panels.col.azioni")} note={tr("panels.col.azioni.nota")}>
              <table className="tab-schede">
                <thead>
                  <tr>
                    <th scope="col" className="w-[34%]">
                      {tr("panels.col.azione")}
                    </th>
                    <th scope="col">{tr("panels.col.who_executes")}</th>
                    <th scope="col">{tr("panels.col.who_requests")}</th>
                  </tr>
                </thead>
                <tbody>
                  {OP_KINDS.map((k) => (
                    <tr key={k}>
                      <td className="intera">
                        <b>{tr(`panels.az.${k}`)}</b>
                      </td>
                      <td data-l={tr("panels.col.who_executes")}>{tr(ESEGUE[k])}</td>
                      <td data-l={tr("panels.col.who_requests")}>
                        {tr(A_PARTE.includes(k) ? "panels.col.chiede.separately" : "panels.col.chiede.segue")}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <p className="mt-3 mb-0 max-w-[90ch] text-[13.5px] text-muted">
                {tr("panels.col.azioni.outside")}{" "}
                <Link to="/settings/vulnerabilities" search={{ tab: "actions" }}>
                  {tr("panels.col.vai.azioni")}
                </Link>
              </p>
            </Sezione>
          </>
        )}
      </div>
      {ev && (
        <Dialog title={tr(ev.quando)} onClose={() => setEv(null)} wide>
          <p className="m-0 text-[14px]">{tr(ev.nota)}</p>
          {ev.command && (
            <>
              <h3 className="m-0 text-[14px]">{tr("panels.col.with_command")}</h3>
              <pre className="m-0 overflow-x-auto border border-hair bg-side p-3 font-mono text-[12.5px] whitespace-pre-wrap">
                {ev.command}
              </pre>
            </>
          )}
          {/* i18n-ok: la chiamata, com'è. */}
          {ev.corpo && (
            <>
              <h3 className="m-0 text-[14px]">{tr("panels.col.with_call")}</h3>
              <pre className="m-0 max-h-80 overflow-auto border border-hair bg-side p-3 font-mono text-[12.5px] whitespace-pre-wrap">{`POST /api/v1/devsecops/${ev.path}\n\n${JSON.stringify({ format: "regia.devsecops/v1", ...ev.corpo }, null, 2)}`}</pre>
            </>
          )}
        </Dialog>
      )}
    </>
  );
}
