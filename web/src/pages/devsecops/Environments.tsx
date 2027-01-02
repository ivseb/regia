import { usePages } from "../../components/Pages";
import { featureOn } from "../../modules";
import { useMe } from "../../shell";
// DevSecOps, «Ambienti» (/devsecops/environments): quali versioni girano davvero, e quante critiche e alte hanno,
// prodotto per prodotto. Le colonne sono gli ambienti che arrivano dalle pipeline, con i loro nomi. Chi non ha
// problemi sta dietro un pulsante. Sotto, gli ambienti temporanei e ciò che non risulta installato.
// «Indirizzi ed esposizione» (vista=installazioni) è l'elenco di pages/devsecops/InstallationsList.tsx.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import {
  ThirdPartyLabel,
  SourceFilter,
  envApi,
  useSource,
  type EnvColumn,
  type MatrixApp,
  type MatrixCell,
  type MatrixService,
} from "../../components/environments";
import { tr } from "../../i18n/core";
import { ErrorNote, Loading } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import { useNarrow } from "../../components/timeline";
import { InstallationsList } from "./InstallationsList";
import { matrixRows, startingKind, withKind, type EnvironmentsSearch, type Tipo } from "./environmentsSearch";
import { Azione, Severe, Mono, ServiceName, Panel, Scelta, Sezione, giorno, quando } from "./parts";

const FONTE: Record<string, () => string> = {
  gitops: () => tr("panels.qa.gitops"),
  inventory: () => tr("panels.qa.inventory"),
  scan: () => tr("panels.qa.signalScan"),
  pipeline: () => tr("panels.env.fonte.pipeline"),
  manual: () => tr("panels.env.fonte.manual"),
  release: () => tr("panels.qa.releaseReport"),
};

/** Una versione in un ambiente: prima le vulnerabilità, poi la versione e ciò che c'è da sapere. */
export function Cella({ c }: { c: MatrixCell }) {
  const w = c.waiting;
  const releases = featureOn(useMe().data, "releases");
  return (
    <span className="flex min-w-0 flex-col">
      <Severe analyzed={c.analyzed} critical={c.critical} high={c.high} />
      {c.kev > 0 && (
        <span className="text-[13px] font-semibold text-danger" title={tr("vulnerabilities.kev.title")}>
          {tr("environments.matrice.kev", { count: c.kev })}
        </span>
      )}
      {releases && c.release_id ? (
        <Link to="/releases/$id" params={{ id: c.release_id }} className="nome" title={tr("releases.open_release")}>
          <Mono>{c.version}</Mono>
        </Link>
      ) : (
        <Mono>{c.version}</Mono>
      )}
      {w && (
        <span className="text-[13px] font-semibold text-flag" data-testid="in-attesa">
          {w.note
            ? tr("panels.env.pending_note", { version: w.version, note: w.note })
            : w.approved_at
              ? tr("panels.env.approvata", { version: w.version, day: giorno(w.approved_at) })
              : tr("panels.env.incoming", { version: w.version })}
        </span>
      )}
      {c.health === "degraded" && (
        <span className="text-[13px] font-semibold text-danger" data-testid="degradata">
          {tr("panels.env.degradata")}
        </span>
      )}
      {c.failed && (
        <span className="text-[13px] text-flag" data-testid="deploy-fallito">
          {tr("environments.matrice.fallito", { version: c.failed.version, day: giorno(c.failed.at) })}
        </span>
      )}
      {!c.analyzed && c.other_scan && (
        <span className="text-[13px] text-muted" data-testid="altra-analisi">
          {tr("panels.env.other_analysis", { version: c.other_scan.version })}
        </span>
      )}
      {c.hotfix ? (
        <span className="text-[13px]">{tr("panels.env.hotfix")}</span>
      ) : (
        c.behind && <span className="text-[13px]">{tr("panels.env.indietro", { env: c.behind })}</span>
      )}
      <span className="text-[13px] text-muted" title={tr("environments.matrice.runs_since", { day: giorno(c.since) })}>
        {[FONTE[c.source ?? ""]?.() ?? tr("panels.qa.unknownSource"), quando(c.signal_at ?? c.since)]
          .filter(Boolean)
          .join(", ")}
      </span>
      {c.analyzed && c.scanned_at && (
        <span className="text-[13px] text-muted">{tr("panels.qa.reported", { day: giorno(c.scanned_at) })}</span>
      )}
      {c.exposure === "internet" && <span className="text-[13px] text-muted">{tr("panels.env.internet")}</span>}
    </span>
  );
}

const Vuota = () => (
  <span className="text-muted" title={tr("panels.env.does_not_run")}>
    <span aria-hidden="true">–</span>
    <span className="sr-only">{tr("panels.env.does_not_run")}</span>
  </span>
);

type Somma = { n: number; critical: number; high: number; mai: boolean };
function somma(cells: (MatrixCell | undefined)[]): Somma | null {
  const v = cells.filter((c): c is MatrixCell => !!c);
  if (v.length === 0) return null;
  return {
    n: v.length,
    critical: v.reduce((a, c) => a + c.critical, 0),
    high: v.reduce((a, c) => a + c.high, 0),
    mai: v.some((c) => !c.analyzed),
  };
}

function SevereSum({ s }: { s: Somma }) {
  return (
    <>
      {(s.critical + s.high > 0 || !s.mai) && <Severe analyzed critical={s.critical} high={s.high} />}
      {s.mai && <span className="block text-[13px] font-semibold text-flag">{tr("panels.env.some_never")}</span>}
    </>
  );
}

/** Niente da dire: analizzata, nessuna critica o alta, installata, in salute. */
const quieta = (c: MatrixCell | undefined) =>
  !c || (c.analyzed && c.critical + c.high === 0 && !c.waiting && !c.failed && !c.hotfix && c.health !== "degraded");

function Riga({
  nome,
  below,
  celle,
  envs,
  rientro,
  aperta,
  testid,
}: {
  nome: ReactNode;
  below?: ReactNode;
  celle: (e: string) => ReactNode;
  envs: EnvColumn[];
  rientro?: boolean;
  aperta?: boolean;
  testid: string;
}) {
  return (
    <tr
      className={`align-top ${aperta ? "border-b border-rule" : "border-b border-hair"}`}
      data-testid={`riga-${testid}`}
    >
      <th
        scope="row"
        className={`sticky left-0 z-[1] min-w-[180px] bg-bg py-3 pr-4 text-left font-normal ${rientro ? "pl-5" : ""}`}
      >
        {nome}
        {below && <span className="block text-[13px] text-muted">{below}</span>}
      </th>
      {envs.map((e) => (
        <td key={e.name} className="min-w-[150px] py-3 pr-4" data-testid={`cella-${testid}-${e.name}`}>
          {celle(e.name) ?? <Vuota />}
        </td>
      ))}
    </tr>
  );
}

const cella = (s: MatrixService) => (e: string) => (s.cells[e] ? <Cella c={s.cells[e]} /> : null);

/** Il prodotto: con un componente solo è una riga, con più si apre. */
function Product({
  a,
  envs,
  aperto,
  onOpen,
}: {
  a: MatrixApp;
  envs: EnvColumn[];
  aperto: boolean;
  onOpen: () => void;
}) {
  const titolo = a.id ? a.title || a.ref || "" : tr("environments.matrice.no_application");
  if (a.services.length === 1) {
    const s = a.services[0];
    return (
      <Riga
        testid={s.name}
        envs={envs}
        celle={cella(s)}
        nome={<ServiceName name={s.name} app={a.ref} title={titolo} origin={a.origin} />}
        below={[a.id && titolo !== s.name ? titolo : "", a.team ?? ""].filter(Boolean).join(", ")}
      />
    );
  }
  return (
    <>
      <Riga
        testid={titolo}
        envs={envs}
        aperta={aperto}
        nome={
          <>
            <button
              type="button"
              aria-expanded={aperto}
              onClick={onOpen}
              className="cursor-pointer border-0 bg-transparent p-0 text-left font-semibold text-accent underline"
            >
              {titolo}
            </button>{" "}
            <ThirdPartyLabel origin={a.origin} />
          </>
        }
        below={[tr("panels.rel.componenti", { count: a.services.length }), a.team ?? ""].filter(Boolean).join(", ")}
        celle={(e) => {
          const k = somma(a.services.map((s) => s.cells[e]));
          return (
            k && (
              <>
                <SevereSum s={k} />
                <span className="block text-[13px] text-muted">{tr("panels.env.in_components", { count: k.n })}</span>
              </>
            )
          );
        }}
      />
      {aperto &&
        a.services.map((s) => (
          <Riga
            key={s.id}
            testid={s.name}
            envs={envs}
            rientro
            celle={cella(s)}
            nome={<ServiceName name={s.name} app={a.ref} title={titolo} />}
          />
        ))}
    </>
  );
}

/** Sul telefono: una scheda per componente, con l'elenco ambiente → versione. */
function Schede({ apps, envs }: { apps: MatrixApp[]; envs: EnvColumn[] }) {
  return (
    <ul className="m-0 flex list-none flex-col border-t-2 border-rule p-0" data-testid="matrice-ambienti">
      {apps.flatMap((a) =>
        a.services.map((s) => {
          const righe = envs.filter((e) => s.cells[e.name]);
          return righe.length === 0 ? null : (
            <li key={s.id} className="flex flex-col gap-2 border-b border-hair py-3.5" data-testid={`riga-${s.name}`}>
              <span>
                <ServiceName name={s.name} app={a.ref} title={a.title} origin={a.origin} />
                {a.id && a.title !== s.name && <span className="block text-[13px] text-muted">{a.title}</span>}
              </span>
              <dl className="m-0 flex flex-col gap-2">
                {righe.map((e) => (
                  <div
                    key={e.name}
                    className="grid grid-cols-[112px_minmax(0,1fr)] gap-2.5"
                    data-testid={`cella-${s.name}-${e.name}`}
                  >
                    <dt className="text-[13px] text-muted [overflow-wrap:anywhere]">{e.name}</dt>
                    <dd className="m-0 min-w-0">
                      <Cella c={s.cells[e.name]} />
                    </dd>
                  </div>
                ))}
              </dl>
            </li>
          );
        }),
      )}
    </ul>
  );
}

/** `shown`: le applicazioni in vista; `all`: anche quelle senza problemi tenute da parte, che la ricerca trova. */
function Matrice({ all, shown, envs }: { all: MatrixApp[]; shown: MatrixApp[]; envs: EnvColumn[] }) {
  const narrow = useNarrow();
  const [aperti, setOpenOnes] = useState<string[]>([]);
  const [word, setWord] = useState("");
  const apps = matrixRows(all, shown, word);
  const page = usePages(apps, word.trim());
  const controls = (all.length > 25 || word) && (
    <div className="flex flex-wrap items-center gap-2 py-2">
      <input
        type="search"
        className="field max-w-xs"
        aria-label={tr("scale.narrow")}
        placeholder={tr("scale.narrow")}
        value={word}
        onChange={(e) => setWord(e.target.value)}
      />
      {page.controls}
      {apps.length === 0 && (
        <p role="status" className="m-0 text-muted">
          {tr("scale.empty")}
        </p>
      )}
    </div>
  );
  if (narrow)
    return (
      <>
        {controls}
        <Schede apps={page.items} envs={envs} />
      </>
    );
  const solo = apps.length === 1;
  return (
    <div className="overflow-x-auto" data-testid="matrice-ambienti">
      {controls}
      <table className="w-full border-collapse">
        <thead>
          <tr className="align-bottom">
            <th
              scope="col"
              className="sticky left-0 z-[1] border-b-2 border-rule bg-bg pr-4 pb-2 text-left text-[13px] font-semibold text-muted"
            >
              {tr("panels.env.prodotto")}
            </th>
            {envs.map((e) => {
              const k = somma(apps.flatMap((a) => a.services.map((s) => s.cells[e.name])));
              return (
                <th
                  key={e.name}
                  scope="col"
                  className="border-b-2 border-rule pr-4 pb-2 text-left text-[13.5px] font-normal"
                >
                  <span className="block text-[15.5px] font-bold">{e.name}</span>
                  {k ? <SevereSum s={k} /> : <span className="text-muted">{tr("panels.env.empty_env")}</span>}
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {page.items.map((a) => {
            const k = a.id || "senza";
            return (
              <Product
                key={k}
                a={a}
                envs={envs}
                aperto={solo || aperti.includes(k)}
                onOpen={() => setOpenOnes((l) => (l.includes(k) ? l.filter((x) => x !== k) : [...l, k]))}
              />
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function AmbientiPage({
  search,
  onSearch,
}: {
  search: EnvironmentsSearch;
  onSearch: (s: EnvironmentsSearch) => void;
}) {
  const { origine, setSource } = useSource({ soloPagina: !!search.app });
  const [show, setShow] = useState(false);
  const [come, setCome] = useState(false);
  const f = { application: search.app, origin: origine || undefined };
  const q = useQuery({
    queryKey: ["devsecops", "env-matrix", f],
    queryFn: () => envApi.matrix(f),
    placeholderData: keepPreviousData,
    enabled: search.view !== "installations",
  });
  const d = q.data;
  if (search.view === "installations") {
    return (
      <Panel title={tr("panels.ambienti")} testid="pannello-ambienti">
        <p className="m-0">
          <Link to="/devsecops/environments">{tr("panels.env.torna")}</Link>
        </p>
        <Sezione title={tr("panels.env.addresses")} note={tr("panels.env.addresses.nota")}>
          <div className="pt-4">
            <InstallationsList search={search} onSearch={onSearch} />
          </div>
        </Sezione>
      </Panel>
    );
  }
  const conProd = !!d?.envs.some((e) => e.production);
  const withOthers = !!d?.envs.some((e) => !e.production);
  // Aperta su un'applicazione precisa si vede tutto il suo percorso; altrimenti si parte dalla produzione.
  const tipo: Tipo = conProd && withOthers ? (search.kind ?? startingKind(search)) : "all";
  const otherKind = conProd && withOthers && tipo !== startingKind(search);
  const envs = (d?.envs ?? []).filter((e) => tipo === "all" || e.production === (tipo === "production"));
  const inVista = (d?.apps ?? [])
    .map((a) => ({ ...a, services: a.services.filter((s) => envs.some((e) => s.cells[e.name])) }))
    .filter((a) => a.services.length > 0);
  // In questi ambienti non gira niente, ma in altri sì: è il filtro, non una pipeline che manca.
  const runsSomewhere = !!d?.apps.some((a) => a.services.some((s) => Object.keys(s.cells).length > 0));
  const quiete = inVista.filter((a) => a.services.every((s) => envs.every((e) => quieta(s.cells[e.name]))));
  // Se nessuno ha problemi non si nasconde niente: una pagina vuota non direbbe che cosa gira.
  const hide = !show && !search.app && quiete.length > 0 && quiete.length < inVista.length;
  const apps = hide ? inVista.filter((a) => !quiete.includes(a)) : inVista;
  const senza = (d?.apps ?? []).flatMap((a) =>
    a.services.filter((s) => Object.keys(s.cells).length === 0).map((s) => ({ a, s })),
  );
  const temp = tipo === "production" ? [] : (d?.temporary ?? []);
  return (
    <Panel aiuto={tr("panels.env.intro")} title={tr("panels.ambienti")} testid="pannello-ambienti">
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-end gap-x-5 gap-y-3">
          {conProd && withOthers && (
            <Scelta
              label={tr("panels.env.quali")}
              value={tipo}
              onChange={(t) => onSearch(withKind(search, t))}
              testid="ambienti-tipo"
              options={[
                { key: "production", label: tr("panels.env.produzione") },
                { key: "others", label: tr("panels.env.others_m") },
                { key: "all", label: tr("panels.env.tutti") },
              ]}
            />
          )}
          <SourceFilter origine={origine} setSource={setSource} />
          {search.app && (
            <button type="button" className="btn py-1.5" onClick={() => onSearch({ ...search, app: undefined })}>
              {tr("panels.all_applications")}
            </button>
          )}
        </div>
      </div>
      <div className="flex min-w-0 flex-col gap-3">
        <ErrorNote error={q.error} />
        {q.isPending && <Loading rows={6} />}
        {d && inVista.length === 0 && (
          <p className="m-0 max-w-[70ch] text-muted" data-testid="matrice-vuota">
            {search.app || origine || otherKind || runsSomewhere ? (
              tr("panels.env.empty_filters")
            ) : (
              <>
                {tr("panels.env.vuoto")} <Link to="/settings/links">{tr("panels.how_to_connect")}</Link>
              </>
            )}
          </p>
        )}
        {apps.length > 0 && <Matrice all={inVista} shown={apps} envs={envs} />}
        {(hide || (show && quiete.length > 0)) && (
          <p className="m-0">
            <button
              type="button"
              className="cursor-pointer border-0 bg-transparent p-0 text-left text-accent underline"
              onClick={() => setShow((v) => !v)}
              data-testid="mostra-quiete"
            >
              {show ? tr("panels.env.hide") : tr("panels.env.show", { count: quiete.length })}
            </button>
          </p>
        )}
        {d && d.envs.length > 0 && (
          <p className="m-0 text-[13.5px] text-muted">
            {tr("panels.env.chi_lo_dice")}{" "}
            <button
              type="button"
              className="cursor-pointer border-0 bg-transparent p-0 text-accent underline"
              onClick={() => setCome(true)}
            >
              {tr("panels.env.come")}
            </button>
            {". "}
            <Link to="/devsecops/environments" search={{ view: "installations" }} data-testid="vai-installazioni">
              {tr("panels.env.addresses")}
            </Link>
          </p>
        )}
      </div>
      {temp.length > 0 && (
        <Sezione
          title={tr("panels.env.temporary_many")}
          note={tr("panels.env.temporary_many.nota")}
          testid="ambienti-temporanei"
        >
          <table className="tab-schede">
            <thead>
              <tr>
                <th scope="col">{tr("environments.installazioni.ambiente")}</th>
                <th scope="col">{tr("panels.col.applicazione")}</th>
                <th scope="col">{tr("panels.env.ramo")}</th>
                <th scope="col">{tr("panels.env.last_use")}</th>
                <th scope="col">{tr("panels.col.scadenza")}</th>
                <th scope="col">
                  <span className="sr-only">{tr("panels.col.azione")}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {temp.map((t) => (
                <tr key={t.id + t.service_id}>
                  <td className="intera">
                    <b>{t.name}</b>
                    {t.forgotten && (
                      <span className="block text-[13.5px] font-semibold text-flag">
                        {tr(t.forgotten === "branch" ? "panels.env.missed.ramo" : "panels.env.missed.scaduto")}
                      </span>
                    )}
                  </td>
                  <td data-l={tr("panels.col.applicazione")}>
                    <ServiceName name={t.service} app={t.application_ref} />
                  </td>
                  <td data-l={tr("panels.env.ramo")}>
                    {t.branch ? <Mono>{t.branch}</Mono> : <span className="text-muted">{tr("panels.non_si_sa")}</span>}
                  </td>
                  <td data-l={tr("panels.env.last_use")}>{quando(t.last_at)}</td>
                  <td data-l={tr("panels.col.scadenza")}>
                    {t.expires_at ? giorno(t.expires_at) : <span className="text-muted">{tr("panels.nessuna")}</span>}
                  </td>
                  <td className="fai">
                    {t.forgotten ? (
                      <Azione r={{ kind: "remove_environment", service: t.service_id, environment: t.id }} />
                    ) : null}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Sezione>
      )}
      {(senza.length > 0 || (d?.no_data?.length ?? 0) > 0) && !otherKind && (
        <p className="m-0 max-w-[90ch] text-muted" data-testid="non-installate">
          {tr("panels.env.not_installed")}{" "}
          {[
            ...senza.map(({ a, s }) => ({
              key: s.id,
              name: s.name,
              app: a.ref,
              extra: s.published ? ` ${s.published.version}` : "",
            })),
            ...(d?.no_data ?? []).map((a) => ({
              key: a.ref,
              name: a.title || a.ref,
              app: a.ref as string | null,
              extra: "",
            })),
          ].map((x, i) => (
            <span key={x.key}>
              {i > 0 && ", "}
              {x.app ? (
                <Link to="/devsecops/applications/$key" params={{ key: x.app }}>
                  {x.name}
                </Link>
              ) : (
                x.name
              )}
              {x.extra && <Mono>{x.extra}</Mono>}
            </span>
          ))}
          .
        </p>
      )}
      {come && (
        <Dialog title={tr("panels.env.come.titolo")} onClose={() => setCome(false)} wide>
          <p className="m-0 text-[14px]">{tr("panels.env.come.intro")}</p>
          <ol className="m-0 flex list-decimal flex-col gap-1.5 pl-5 text-[14px]">
            <li>{tr("panels.env.come.1")}</li>
            <li>{tr("panels.env.come.2")}</li>
            <li>{tr("panels.env.come.3")}</li>
          </ol>
          <p className="m-0 text-[14px]">{tr("panels.env.come.fine")}</p>
        </Dialog>
      )}
    </Panel>
  );
}
