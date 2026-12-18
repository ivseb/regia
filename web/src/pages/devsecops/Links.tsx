import { useFilteredPages } from "../../components/Pages";
// Configurazione → Collegamenti (/configurazione/collegamenti): che cosa la pipeline racconta a Regia, con un
// esempio per ogni evento, come si collega, che cosa arriva oggi da ogni applicazione (GET /devsecops/signals)
// e quali azioni Regia può chiedere ai repository. Ciò che non arriva si vede come mancante, mai come a posto.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { crumbs } from "../../crumbs";
import { tr, type Key } from "../../i18n/core";
import { SEGNALI, pannelliApi, type Segnale } from "../../panelsApi";
import { PipelineGuide } from "./PipelineGuide";
import { cveOnly } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading } from "../../ui";
import { OP_KINDS, type OpKind } from "../../vulnOps";
import { Dialog } from "../work-ui";
import { Mono, NomeServizio, Sezione, giorno } from "./parts";
import { nomeProvider } from "./Development";

type Evento = { id: string; quando: Key; accende: Key; nota: Key; path: string; comando?: string; corpo?: object };

const svc = (name: string) => ({ name });
/** Gli eventi, nell'ordine in cui succedono. I nomi negli esempi sono inventati. */
const EVENTI: Evento[] = [
  {
    id: "branches",
    quando: "pannelli.col.ev.branches",
    accende: "pannelli.sviluppo",
    nota: "pannelli.col.ev.branches.nota",
    path: "branches",
    comando: "regia-ci branch",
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
    quando: "pannelli.col.ev.checks",
    accende: "pannelli.sviluppo",
    nota: "pannelli.col.ev.checks.nota",
    path: "check-runs",
    comando: "regia-ci check --name prove --outcome passed",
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
    quando: "pannelli.col.ev.vulns",
    accende: "pannelli.vulnerabilita",
    nota: "pannelli.col.ev.vulns.nota",
    path: "vuln-reports",
    comando: "regia-ci scan --image IMMAGINE --branch develop",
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
    quando: "pannelli.col.ev.findings",
    accende: "pannelli.vulnerabilita",
    nota: "pannelli.col.ev.findings.nota",
    path: "findings",
    comando: "regia-ci findings --category secret --file risultati.sarif",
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
    quando: "pannelli.col.ev.updates",
    accende: "pannelli.sviluppo",
    nota: "pannelli.col.ev.updates.nota",
    path: "dependency-updates",
    comando: "regia-ci updates --file aggiornamenti.json",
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
    quando: "pannelli.col.ev.releases",
    accende: "pannelli.rilasci",
    nota: "pannelli.col.ev.releases.nota",
    path: "releases",
    comando: "regia-ci release --version-id 1.8.0 --state candidate",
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
    quando: "pannelli.col.ev.deployments",
    accende: "pannelli.ambienti",
    nota: "pannelli.col.ev.deployments.nota",
    path: "deployments",
    comando: "regia-ci deploy --environment produzione-estero --status waiting",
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
    quando: "pannelli.col.ev.junit",
    accende: "pannelli.rilasci",
    nota: "pannelli.col.ev.junit.nota",
    path: "",
    comando: "regia-ci junit --file junit.xml",
  },
  {
    id: "lifecycles",
    quando: "pannelli.col.ev.lifecycles",
    accende: "pannelli.per.titolo",
    nota: "pannelli.col.ev.lifecycles.nota",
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
  rescan: "pannelli.col.esegue.pipeline",
  prepare_fix: "pannelli.col.esegue.pipeline",
  renovate: "pannelli.col.esegue.renovate",
  rerun: "pannelli.col.esegue.ci",
  rebuild_image: "pannelli.col.esegue.pipeline",
  close_update: "pannelli.col.esegue.git",
  merge_update: "pannelli.col.esegue.git",
  prepare_release: "pannelli.col.esegue.pipeline",
  remove_environment: "pannelli.col.esegue.pipeline",
};
const A_PARTE: OpKind[] = ["merge_update", "prepare_release"];

function UnSegnale({ s }: { s: Segnale }) {
  if (s.state === "none") return <span className="text-muted">{tr("pannelli.col.non_serve")}</span>;
  if (s.state === "missing") return <span className="font-semibold text-flag">{tr("pannelli.col.non_arriva")}</span>;
  return (
    <span className="text-ok" title={s.at ? tr("pannelli.col.ultimo", { day: giorno(s.at) }) : undefined}>
      {tr("pannelli.col.arriva")}
    </span>
  );
}

export function CollegamentiPage() {
  const focus = cveOnly(useMe().data);
  const [ev, setEv] = useState<Evento | null>(null);
  const q = useQuery({ queryKey: ["pannelli", "segnali"], queryFn: () => pannelliApi.segnali() });
  const items = q.data?.items ?? [];
  const slice = useFilteredPages(items, (s) => [s.service, s.application, s.application_ref, s.repository, s.provider]);
  return (
    <>
      <PageHeader
        path={crumbs("configuration", "devsecops")}
        title={tr("pannelli.col.titolo")}
        aiuto={tr("pannelli.col.intro")}
      />
      <div
        className="pannello flex max-w-[1320px] min-w-0 flex-col gap-9 px-4 pb-24 md:px-7"
        data-testid="collegamenti"
      >
        <PipelineGuide items={items} refresh={() => void q.refetch()} />
        <Sezione
          title={tr("pannelli.col.che_arriva")}
          note={tr("pannelli.col.che_arriva.nota")}
          testid="che-cosa-arriva"
        >
          <ErrorNote error={q.error} />
          {q.isPending && <Loading className="pt-4" rows={4} />}
          {q.data && items.length === 0 && <p className="mt-4 mb-0 text-muted">{tr("pannelli.col.vuoto")}</p>}
          {slice.controls}
          {items.length > 0 && (
            <table className="tab-schede">
              <thead>
                <tr>
                  <th scope="col" className="w-[28%]">
                    {tr("pannelli.col.applicazione")}
                  </th>
                  {SEGNALI.map((k) => (
                    <th key={k} scope="col">
                      {tr(`pannelli.col.seg.${k}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {slice.items.map((s) => (
                  <tr key={s.service_id} data-testid={`segnali-${s.service}`}>
                    <td className="intera">
                      <NomeServizio name={s.service} app={s.application_ref} title={s.application} origin={s.origin} />
                      <span className="block text-[13px] text-muted">
                        {[s.provider && nomeProvider(s.provider), s.repository].filter(Boolean).join(", ")}
                      </span>
                      {s.last_seen_at && (
                        <span className="block text-[12px] text-muted">
                          {tr("adozione.real")} · {new Date(s.last_seen_at).toLocaleString()}
                        </span>
                      )}
                    </td>
                    {SEGNALI.map((k) => (
                      <td key={k} data-l={tr(`pannelli.col.seg.${k}`)}>
                        <UnSegnale s={s[k]} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Sezione>
        <Sezione title={tr("pannelli.col.eventi")} note={tr("pannelli.col.eventi.nota")}>
          <table className="tab-schede">
            <thead>
              <tr>
                <th scope="col" className="w-[45%]">
                  {tr("pannelli.col.quando")}
                </th>
                <th scope="col">{tr("pannelli.col.evento")}</th>
                <th scope="col">{tr("pannelli.col.accende")}</th>
                <th scope="col">
                  <span className="sr-only">{tr("pannelli.col.azione")}</span>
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
                  <td data-l={tr("pannelli.col.evento")}>
                    <Mono>{e.path || e.id}</Mono>
                  </td>
                  <td data-l={tr("pannelli.col.accende")}>{tr(e.accende)}</td>
                  <td className="fai">
                    <button type="button" className="btn py-1.5" onClick={() => setEv(e)}>
                      {tr("pannelli.col.esempio")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Sezione>
        {!focus && (
          <>
            <Sezione title={tr("pannelli.col.come")}>
              <div className="grid grid-cols-1 gap-x-9 gap-y-5 pt-4 md:grid-cols-3">
                <div>
                  <h3>{tr("pannelli.col.come.comando")}</h3>
                  <p className="mt-1 mb-0">{tr("pannelli.col.come.comando.t")}</p>
                </div>
                <div>
                  <h3>{tr("pannelli.col.come.chiamata")}</h3>
                  <p className="mt-1 mb-0">{tr("pannelli.col.come.chiamata.t")}</p>
                </div>
                <div>
                  <h3>{tr("pannelli.col.come.connettore")}</h3>
                  <p className="mt-1 mb-0">{tr("pannelli.col.come.connettore.t")}</p>
                </div>
              </div>
              <p className="mt-5 mb-0 flex flex-wrap gap-x-5 gap-y-1.5">
                <Link to="/devsecops/vulnerabilita/prepara">{tr("pannelli.col.vai.prepara")}</Link>
                <Link to="/profilo">{tr("pannelli.col.vai.token")}</Link>
                <Link to="/configurazione/devsecops">{tr("pannelli.col.vai.ambienti")}</Link>
                <Link to="/configurazione/devsecops/politica">{tr("pannelli.col.vai.politica")}</Link>
              </p>
            </Sezione>
            <Sezione title={tr("pannelli.col.azioni")} note={tr("pannelli.col.azioni.nota")}>
              <table className="tab-schede">
                <thead>
                  <tr>
                    <th scope="col" className="w-[34%]">
                      {tr("pannelli.col.azione")}
                    </th>
                    <th scope="col">{tr("pannelli.col.chi_esegue")}</th>
                    <th scope="col">{tr("pannelli.col.chi_chiede")}</th>
                  </tr>
                </thead>
                <tbody>
                  {OP_KINDS.map((k) => (
                    <tr key={k}>
                      <td className="intera">
                        <b>{tr(`pannelli.az.${k}`)}</b>
                      </td>
                      <td data-l={tr("pannelli.col.chi_esegue")}>{tr(ESEGUE[k])}</td>
                      <td data-l={tr("pannelli.col.chi_chiede")}>
                        {tr(A_PARTE.includes(k) ? "pannelli.col.chiede.a_parte" : "pannelli.col.chiede.segue")}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <p className="mt-3 mb-0 max-w-[90ch] text-[13.5px] text-muted">
                {tr("pannelli.col.azioni.fuori")}{" "}
                <Link to="/configurazione/vulnerabilita" search={{ scheda: "azioni" }}>
                  {tr("pannelli.col.vai.azioni")}
                </Link>
              </p>
            </Sezione>
          </>
        )}
      </div>
      {ev && (
        <Dialog title={tr(ev.quando)} onClose={() => setEv(null)} wide>
          <p className="m-0 text-[14px]">{tr(ev.nota)}</p>
          {ev.comando && (
            <>
              <h3 className="m-0 text-[14px]">{tr("pannelli.col.con_comando")}</h3>
              <pre className="m-0 overflow-x-auto border border-hair bg-side p-3 font-mono text-[12.5px] whitespace-pre-wrap">
                {ev.comando}
              </pre>
            </>
          )}
          {/* i18n-ok: la chiamata, com'è. */}
          {ev.corpo && (
            <>
              <h3 className="m-0 text-[14px]">{tr("pannelli.col.con_chiamata")}</h3>
              <pre className="m-0 max-h-80 overflow-auto border border-hair bg-side p-3 font-mono text-[12.5px] whitespace-pre-wrap">{`POST /api/v1/devsecops/${ev.path}\n\n${JSON.stringify({ format: "regia.devsecops/v1", ...ev.corpo }, null, 2)}`}</pre>
            </>
          )}
        </Dialog>
      )}
    </>
  );
}
