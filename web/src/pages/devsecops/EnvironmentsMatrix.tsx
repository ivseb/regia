// Viste per ambiente di DevSecOps: la matrice «dove gira» (applicazioni → servizi × ambienti).
// Ogni cella è la versione che gira in quell'ambiente, da quando, con le critiche e le alte di
// quella versione; «mai analizzata» in rosso, perché senza analisi non vuol dire pulita. La colonna
// «Rami» (solo se ci sono analisi di rami) mostra ciò che sta arrivando, fuori dai numeri.
// Gli ambienti sono quelli dei deploy, con i loro nomi e nell'ordine del catalogo: niente nomi imposti.
// Usata dalla scheda «Applicazioni» (Applicazioni.tsx) e dalla scheda dell'applicazione (Devsecops.tsx).
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import {
  EtichettaTerzeParti,
  envApi,
  type BranchCell,
  type EnvColumn,
  type EnvMatrix,
  type MatrixApp,
  type MatrixCell,
  type MatrixService,
} from "../../environments";
import { tr } from "../../i18n/core";
import { ErrorNote, Loading, SectionTitle, ago } from "../../ui";
import { useNarrow } from "../timeline";
import { SEV_MARK, day } from "../vulnerabilities/parts";

/**
 * Nota in più per una cella, dai dati di chi usa la matrice (per esempio lo stato dell'ultimo
 * deploy nella scheda dell'applicazione). `cell` manca se lì non gira nessuna versione.
 */
export type CellNote = (serviceId: string, env: string, cell: MatrixCell | undefined) => ReactNode;

type Props = {
  data: EnvMatrix;
  /** L'ambiente da evidenziare («*» o vuoto: nessuno). */
  env?: string;
  /** Una sola applicazione (la sua scheda): niente righe di intestazione delle applicazioni. */
  oneApp?: boolean;
  note?: CellNote;
};

const sameEnv = (a: string | undefined, b: string) => !!a && a.toLowerCase() === b.toLowerCase();

/** Giorni interi da una data a oggi (0 = oggi). */
function daysSince(iso: string): number {
  return Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 86_400_000));
}

function EnvName({ e }: { e: EnvColumn }) {
  return (
    <>
      <span className={e.production ? "font-semibold text-fg" : undefined}>{e.name}</span>
      {e.production && !/prod/i.test(e.name) && (
        <span className="ml-1 font-mono text-[10px] text-muted normal-case">
          {tr("environments.matrice.produzione")}
        </span>
      )}
    </>
  );
}

/** Critiche e alte con il segno di gravità; KEV se ce ne sono. */
function Counts({ critical, high, kev, fixable }: { critical: number; high: number; kev?: number; fixable?: number }) {
  if (critical === 0 && high === 0)
    return <span className="text-muted">{tr("environments.matrice.nessuna_grave")}</span>;
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2.5 gap-y-0.5">
      {critical > 0 && (
        <span
          className="inline-flex items-center gap-1.5 whitespace-nowrap font-semibold text-danger"
          title={fixable !== undefined ? tr("environments.matrice.correggibili", { count: fixable }) : undefined}
        >
          <span aria-hidden="true" className={`inline-block size-2.5 ${SEV_MARK.critical}`} />
          {tr("environments.matrice.critiche", { count: critical })}
        </span>
      )}
      {high > 0 && (
        <span className="inline-flex items-center gap-1.5 whitespace-nowrap font-semibold">
          <span aria-hidden="true" className={`inline-block size-2.5 ${SEV_MARK.high}`} />
          {tr("environments.matrice.alte", { count: high })}
        </span>
      )}
      {!!kev && kev > 0 && (
        <span
          className="border border-danger px-1 text-[11px] font-semibold whitespace-nowrap text-danger"
          title={tr("vulnerabilities.kev.title")}
        >
          {tr("environments.matrice.kev", { count: kev })}
        </span>
      )}
    </span>
  );
}

/** Il contenuto di una cella: versione, da quando, CVE della versione, età dell'analisi, deploy fallito. */
function CellBody({ c, published }: { c: MatrixCell; published?: boolean }) {
  return (
    <span className="flex min-w-0 flex-col gap-0.5">
      <span className="flex flex-wrap items-baseline gap-x-2">
        {c.release_id ? (
          <Link
            to="/releases/$id"
            params={{ id: c.release_id }}
            className="font-mono text-[12.5px] tabular [overflow-wrap:anywhere]"
            title={tr("releases.apri_rilascio")}
          >
            {c.version}
          </Link>
        ) : (
          <span className="font-mono text-[12.5px] tabular [overflow-wrap:anywhere]">{c.version}</span>
        )}
        {published ? (
          <span
            className="text-[11.5px] whitespace-nowrap text-muted"
            title={tr("environments.pubblicata.dal", { day: day(c.since) })}
          >
            {ago(c.since)}
          </span>
        ) : (
          <span
            className="text-[11.5px] whitespace-nowrap text-muted"
            title={tr("environments.matrice.gira_dal", { day: day(c.since) })}
          >
            {tr("environments.matrice.da_giorni", { count: daysSince(c.since) })}
          </span>
        )}
      </span>
      {c.analyzed ? (
        <>
          <span className="text-[12px]">
            <Counts critical={c.critical} high={c.high} kev={c.kev} fixable={c.fixable_critical} />
          </span>
          {c.scanned_at && (
            <span className="text-[11.5px] text-muted">
              {tr("environments.matrice.analizzata", { quando: ago(c.scanned_at) })}
            </span>
          )}
        </>
      ) : (
        <span
          className="text-[12px] font-semibold text-danger"
          title={tr("environments.matrice.mai_analizzata_title")}
          data-testid="mai-analizzata"
        >
          {tr("environments.matrice.mai_analizzata")}
        </span>
      )}
      {!c.analyzed && c.other_scan && (
        <span className="text-[11.5px] text-muted" data-testid="altra-analisi">
          {tr("environments.matrice.altra_analisi", {
            version: c.other_scan.version,
            quando: ago(c.other_scan.scanned_at),
          })}
        </span>
      )}
      {c.failed && (
        <span className="text-[11.5px] text-flag" data-testid="deploy-fallito">
          {tr("environments.matrice.fallito", { version: c.failed.version, day: day(c.failed.at) })}
        </span>
      )}
    </span>
  );
}

/** L'intestazione «Pubblicata»: pubblicata non vuol dire installata. */
function PublishedHead() {
  return (
    <>
      {tr("environments.pubblicata.colonna")}{" "}
      <span className="font-normal text-muted normal-case">{tr("environments.pubblicata.colonna_nota")}</span>
    </>
  );
}

/** Le analisi dei rami: in grigio, fuori dai numeri degli ambienti. */
function Branches({ list }: { list: BranchCell[] }) {
  if (list.length === 0) return <span className="text-muted">—</span>;
  return (
    <ul className="m-0 flex list-none flex-col gap-1.5 p-0 text-[12px] text-muted">
      {list.map((b) => (
        <li key={b.branch} className="flex min-w-0 flex-col">
          <span className="flex flex-wrap items-baseline gap-x-2">
            <span className="font-mono [overflow-wrap:anywhere]">{b.branch}</span>
            {b.version && <span className="font-mono tabular [overflow-wrap:anywhere]">{b.version}</span>}
          </span>
          <span className="flex flex-wrap items-baseline gap-x-2">
            {b.critical === 0 && b.high === 0 ? (
              <span>{tr("environments.matrice.nessuna_grave")}</span>
            ) : (
              <span className="whitespace-nowrap">
                {[
                  b.critical > 0 ? tr("environments.matrice.critiche", { count: b.critical }) : "",
                  b.high > 0 ? tr("environments.matrice.alte", { count: b.high }) : "",
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
            )}
            <span className="text-[11px]">
              {tr("environments.matrice.ramo_analizzato", { quando: ago(b.scanned_at) })}
            </span>
          </span>
        </li>
      ))}
    </ul>
  );
}

/** Il nome dell'applicazione, con il link alla sua scheda se è nel catalogo. */
function AppName({ a }: { a: MatrixApp }) {
  if (!a.id) return <span className="font-semibold text-muted">{tr("environments.matrice.senza_applicazione")}</span>;
  const name = a.title || a.ref || "—";
  return a.ref ? (
    <Link
      to="/e/$key"
      params={{ key: a.ref }}
      search={{ scheda: "produzione" }}
      className="font-semibold no-underline"
      title={tr("environments.matrice.apri_scheda")}
    >
      {name}
    </Link>
  ) : (
    <span className="font-semibold">{name}</span>
  );
}

function AppHead({ a }: { a: MatrixApp }) {
  return (
    <span className="flex flex-wrap items-baseline gap-x-3">
      <AppName a={a} />
      <EtichettaTerzeParti origin={a.origin} />
      {a.team && <span className="text-[12px] text-muted">{a.team}</span>}
      <span className="text-[12px] text-muted">
        {tr("environments.matrice.n_servizi", { count: a.services.length })}
      </span>
    </span>
  );
}

export function EnvironmentsMatrix({ data, env, oneApp, note }: Props) {
  const narrow = useNarrow();
  if (narrow) return <MatriceStretta data={data} env={env} oneApp={oneApp} note={note} />;
  const envs = data.envs;
  // Nella scheda dell'applicazione la colonna è stretta: i rami vanno sotto la tabella.
  const branchCol = data.has_branches && !oneApp;
  const pubCol = !!data.has_published;
  const cols = 1 + envs.length + (pubCol ? 1 : 0) + (branchCol ? 1 : 0);
  const hl = (name: string) => (sameEnv(env, name) ? "bg-sel/40" : "");
  const withBranches = oneApp ? data.apps.flatMap((a) => a.services).filter((s) => s.branches.length > 0) : [];
  return (
    <div className="flex flex-col gap-3">
      <div className="overflow-x-auto" data-testid="matrice-ambienti">
        <table
          className="w-full border-collapse"
          style={{ minWidth: 180 + envs.length * 170 + (pubCol ? 170 : 0) + (branchCol ? 200 : 0) }}
        >
          <thead>
            <tr className="label h-9 text-left align-bottom">
              <th scope="col" className="border-b-2 border-rule pr-3 pb-1">
                {tr("environments.matrice.servizio")}
              </th>
              {envs.map((e) => (
                <th
                  key={e.name}
                  scope="col"
                  className={`border-b-2 border-rule px-3 pb-1 ${hl(e.name)}`}
                  aria-current={sameEnv(env, e.name) ? "true" : undefined}
                >
                  <EnvName e={e} />
                </th>
              ))}
              {pubCol && (
                <th
                  scope="col"
                  className="border-b-2 border-rule px-3 pb-1"
                  title={tr("environments.pubblicata.colonna_title")}
                >
                  <PublishedHead />
                </th>
              )}
              {branchCol && (
                <th
                  scope="col"
                  className="border-b-2 border-rule pl-3 pb-1"
                  title={tr("environments.matrice.in_arrivo_title")}
                >
                  {tr("environments.matrice.rami")}{" "}
                  <span className="font-normal text-muted normal-case">{tr("environments.matrice.in_arrivo")}</span>
                </th>
              )}
            </tr>
          </thead>
          {data.apps.map((a) => (
            <tbody key={a.id || "senza"}>
              {!oneApp && (
                <tr className="border-b border-hair">
                  <th scope="rowgroup" colSpan={cols} className="pt-4 pb-1.5 text-left font-normal">
                    <AppHead a={a} />
                  </th>
                </tr>
              )}
              {a.services.map((s) => (
                <ServiceRow key={s.id} s={s} envs={envs} published={pubCol} branches={branchCol} hl={hl} note={note} />
              ))}
            </tbody>
          ))}
        </table>
      </div>
      {withBranches.length > 0 && (
        <div className="flex flex-col gap-1.5" title={tr("environments.matrice.in_arrivo_title")}>
          <span className="label text-muted">
            {tr("environments.matrice.rami")}{" "}
            <span className="font-normal normal-case">{tr("environments.matrice.in_arrivo")}</span>
          </span>
          {withBranches.map((s) => (
            <div key={s.id} className="flex flex-wrap items-baseline gap-x-4 gap-y-1" data-testid={`rami-${s.name}`}>
              <span className="font-medium">{s.name}</span>
              <Branches list={s.branches} />
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function ServiceRow({
  s,
  envs,
  published,
  branches,
  hl,
  note,
}: {
  s: MatrixService;
  envs: EnvColumn[];
  published: boolean;
  branches: boolean;
  hl: (e: string) => string;
  note?: CellNote;
}) {
  return (
    <tr className="border-b border-hair align-top" data-testid={`riga-${s.name}`}>
      <th scope="row" className="py-2 pr-3 text-left font-medium">
        {s.name}
      </th>
      {envs.map((e) => {
        const c = s.cells[e.name];
        const extra = note?.(s.id, e.name, c);
        return (
          <td key={e.name} className={`px-3 py-2 ${hl(e.name)}`} data-testid={`cella-${s.name}-${e.name}`}>
            {c ? <CellBody c={c} /> : <span className="text-muted">—</span>}
            {extra}
          </td>
        );
      })}
      {published && (
        <td className="px-3 py-2" data-testid={`pubblicata-${s.name}`}>
          {s.published ? <CellBody c={s.published} published /> : <span className="text-muted">—</span>}
        </td>
      )}
      {branches && (
        <td className="py-2 pl-3" data-testid={`rami-${s.name}`}>
          <Branches list={s.branches} />
        </td>
      )}
    </tr>
  );
}

/** Sul telefono: una scheda per servizio, con l'elenco ambiente → versione → CVE. */
function MatriceStretta({ data, env, oneApp, note }: Props) {
  return (
    <div className="flex flex-col gap-4" data-testid="matrice-ambienti">
      {data.apps.map((a) => (
        <section key={a.id || "senza"} className="flex flex-col">
          {!oneApp && (
            <div className="border-b border-rule pb-1.5">
              <AppHead a={a} />
            </div>
          )}
          <ul className="m-0 flex list-none flex-col p-0">
            {a.services.map((s) => (
              <ServiceCard key={s.id} s={s} envs={data.envs} env={env} note={note} />
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

function ServiceCard({ s, envs, env, note }: { s: MatrixService; envs: EnvColumn[]; env?: string; note?: CellNote }) {
  const rows = envs
    .map((e) => ({ e, c: s.cells[e.name], extra: note?.(s.id, e.name, s.cells[e.name]) }))
    .filter((r) => r.c || r.extra);
  return (
    <li className="flex flex-col gap-2 border-b border-hair py-3" data-testid={`riga-${s.name}`}>
      <span className="font-medium">{s.name}</span>
      {rows.length === 0 ? (
        <span className="text-[12.5px] text-muted">{tr("environments.matrice.non_gira")}</span>
      ) : (
        <dl className="m-0 flex flex-col">
          {rows.map(({ e, c, extra }) => (
            <div
              key={e.name}
              className={`grid grid-cols-[88px_minmax(0,1fr)] gap-2 py-1 ${sameEnv(env, e.name) ? "bg-sel/40" : ""}`}
              data-testid={`cella-${s.name}-${e.name}`}
            >
              <dt className="label pt-0.5 text-muted [overflow-wrap:anywhere]">
                <EnvName e={e} />
              </dt>
              <dd className="m-0 min-w-0">
                {c ? <CellBody c={c} /> : <span className="text-muted">—</span>}
                {extra}
              </dd>
            </div>
          ))}
        </dl>
      )}
      {s.published && (
        <div className="grid grid-cols-[88px_minmax(0,1fr)] gap-2" data-testid={`pubblicata-${s.name}`}>
          <span className="label pt-0.5 text-muted" title={tr("environments.pubblicata.colonna_title")}>
            {tr("environments.pubblicata.colonna")}
          </span>
          <CellBody c={s.published} published />
        </div>
      )}
      {s.branches.length > 0 && (
        <div className="flex flex-col gap-1" data-testid={`rami-${s.name}`}>
          <span className="label text-muted" title={tr("environments.matrice.in_arrivo_title")}>
            {tr("environments.matrice.rami")}{" "}
            <span className="font-normal normal-case">{tr("environments.matrice.in_arrivo")}</span>
          </span>
          <Branches list={s.branches} />
        </div>
      )}
    </li>
  );
}

/**
 * «Dove gira» nella scheda di un'applicazione: la matrice dei suoi soli servizi. Non mostra nulla
 * se nessun servizio ha deploy o analisi (la scheda ha già il suo messaggio).
 */
export function DoveGiraApplicazione({ application, note }: { application: string; note?: CellNote }) {
  const m = useQuery({
    queryKey: ["devsecops", "env-matrix", { application }],
    queryFn: () => envApi.matrix({ application }),
    refetchInterval: 60_000,
  });
  if (m.isPending) return <Loading className="m-0 text-muted" rows={2} />;
  if (!m.data) return <ErrorNote error={m.error} />;
  if (m.data.apps.length === 0) return null;
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("environments.matrice.dove_gira")}>
      <SectionTitle aside={<span className="text-[12px] text-muted">{tr("environments.matrice.aside")}</span>}>
        {tr("environments.matrice.dove_gira")}
      </SectionTitle>
      <EnvironmentsMatrix data={m.data} oneApp={m.data.apps.length === 1} note={note} />
    </section>
  );
}
