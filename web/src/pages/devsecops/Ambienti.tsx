import { useFilteredPages } from "../../components/Pages";
import { featureOn } from "../../modules";
import { useMe } from "../../shell";
// DevSecOps, «Ambienti» (/devsecops/ambienti): quali versioni girano davvero, e quante critiche e alte hanno,
// prodotto per prodotto. Le colonne sono gli ambienti che arrivano dalle pipeline, con i loro nomi. Chi non ha
// problemi sta dietro un pulsante. Sotto, gli ambienti temporanei e ciò che non risulta installato.
// «Indirizzi ed esposizione» (vista=installazioni) è l'elenco di pages/devsecops/ElencoInstallazioni.tsx.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import {
  EtichettaTerzeParti,
  FiltroOrigine,
  envApi,
  useOrigine,
  type EnvColumn,
  type MatrixApp,
  type MatrixCell,
  type MatrixService,
} from "../../ambienti";
import { tr } from "../../i18n/core";
import { ErrorNote, Loading } from "../../ui";
import { Dialog } from "../work-ui";
import { useNarrow } from "../timeline";
import { ElencoInstallazioni } from "./ElencoInstallazioni";
import { Azione, Gravi, Mono, NomeServizio, Pannello, Scelta, Sezione, giorno, quando } from "./parti";

type Tipo = "produzione" | "altri" | "tutti";
export type AmbientiSearch = { tipo?: Tipo; app?: string; vista?: "installazioni" };

const FONTE: Record<string, () => string> = {
  gitops: () => tr("pannelli.qa.gitops"),
  inventory: () => tr("pannelli.qa.inventory"),
  scan: () => tr("pannelli.qa.signalScan"),
  pipeline: () => tr("pannelli.amb.fonte.pipeline"),
  manual: () => tr("pannelli.amb.fonte.manual"),
  release: () => tr("pannelli.qa.releaseReport"),
};

/** Una versione in un ambiente: prima le vulnerabilità, poi la versione e ciò che c'è da sapere. */
export function Cella({ c }: { c: MatrixCell }) {
  const w = c.waiting;
  const releases = featureOn(useMe().data, "releases");
  return (
    <span className="flex min-w-0 flex-col">
      <Gravi analyzed={c.analyzed} critical={c.critical} high={c.high} />
      {c.kev > 0 && (
        <span className="text-[13px] font-semibold text-danger" title={tr("vulnerabilita.kev.title")}>
          {tr("ambienti.matrice.kev", { count: c.kev })}
        </span>
      )}
      {releases && c.release_id ? (
        <Link to="/rilasci/$id" params={{ id: c.release_id }} className="nome" title={tr("rilasci.apri_rilascio")}>
          <Mono>{c.version}</Mono>
        </Link>
      ) : (
        <Mono>{c.version}</Mono>
      )}
      {w && (
        <span className="text-[13px] font-semibold text-flag" data-testid="in-attesa">
          {w.note
            ? tr("pannelli.amb.attesa_nota", { version: w.version, note: w.note })
            : w.approved_at
              ? tr("pannelli.amb.approvata", { version: w.version, day: giorno(w.approved_at) })
              : tr("pannelli.amb.in_arrivo", { version: w.version })}
        </span>
      )}
      {c.health === "degraded" && (
        <span className="text-[13px] font-semibold text-danger" data-testid="degradata">
          {tr("pannelli.amb.degradata")}
        </span>
      )}
      {c.failed && (
        <span className="text-[13px] text-flag" data-testid="deploy-fallito">
          {tr("ambienti.matrice.fallito", { version: c.failed.version, day: giorno(c.failed.at) })}
        </span>
      )}
      {!c.analyzed && c.other_scan && (
        <span className="text-[13px] text-muted" data-testid="altra-analisi">
          {tr("pannelli.amb.altra_analisi", { version: c.other_scan.version })}
        </span>
      )}
      {c.hotfix ? (
        <span className="text-[13px]">{tr("pannelli.amb.hotfix")}</span>
      ) : (
        c.behind && <span className="text-[13px]">{tr("pannelli.amb.indietro", { env: c.behind })}</span>
      )}
      <span className="text-[13px] text-muted" title={tr("ambienti.matrice.gira_dal", { day: giorno(c.since) })}>
        {[FONTE[c.source ?? ""]?.() ?? tr("pannelli.qa.unknownSource"), quando(c.signal_at ?? c.since)]
          .filter(Boolean)
          .join(", ")}
      </span>
      {c.analyzed && c.scanned_at && (
        <span className="text-[13px] text-muted">{tr("pannelli.qa.reported", { day: giorno(c.scanned_at) })}</span>
      )}
      {c.exposure === "internet" && <span className="text-[13px] text-muted">{tr("pannelli.amb.internet")}</span>}
    </span>
  );
}

const Vuota = () => (
  <span className="text-muted" title={tr("pannelli.amb.non_gira")}>
    <span aria-hidden="true">–</span>
    <span className="sr-only">{tr("pannelli.amb.non_gira")}</span>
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

function SommaGravi({ s }: { s: Somma }) {
  return (
    <>
      {(s.critical + s.high > 0 || !s.mai) && <Gravi analyzed critical={s.critical} high={s.high} />}
      {s.mai && <span className="block text-[13px] font-semibold text-flag">{tr("pannelli.amb.alcune_mai")}</span>}
    </>
  );
}

/** Niente da dire: analizzata, nessuna critica o alta, installata, in salute. */
const quieta = (c: MatrixCell | undefined) =>
  !c || (c.analyzed && c.critical + c.high === 0 && !c.waiting && !c.failed && !c.hotfix && c.health !== "degraded");

function Riga({
  nome,
  sotto,
  celle,
  envs,
  rientro,
  aperta,
  testid,
}: {
  nome: ReactNode;
  sotto?: ReactNode;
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
        {sotto && <span className="block text-[13px] text-muted">{sotto}</span>}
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
function Prodotto({
  a,
  envs,
  aperto,
  onApri,
}: {
  a: MatrixApp;
  envs: EnvColumn[];
  aperto: boolean;
  onApri: () => void;
}) {
  const titolo = a.id ? a.title || a.ref || "" : tr("ambienti.matrice.senza_applicazione");
  if (a.services.length === 1) {
    const s = a.services[0];
    return (
      <Riga
        testid={s.name}
        envs={envs}
        celle={cella(s)}
        nome={<NomeServizio name={s.name} app={a.ref} title={titolo} origin={a.origin} />}
        sotto={[a.id && titolo !== s.name ? titolo : "", a.team ?? ""].filter(Boolean).join(", ")}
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
              onClick={onApri}
              className="cursor-pointer border-0 bg-transparent p-0 text-left font-semibold text-accent underline"
            >
              {titolo}
            </button>{" "}
            <EtichettaTerzeParti origin={a.origin} />
          </>
        }
        sotto={[tr("pannelli.ril.componenti", { count: a.services.length }), a.team ?? ""].filter(Boolean).join(", ")}
        celle={(e) => {
          const k = somma(a.services.map((s) => s.cells[e]));
          return (
            k && (
              <>
                <SommaGravi s={k} />
                <span className="block text-[13px] text-muted">{tr("pannelli.amb.in_componenti", { count: k.n })}</span>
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
            nome={<NomeServizio name={s.name} app={a.ref} title={titolo} />}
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
                <NomeServizio name={s.name} app={a.ref} title={a.title} origin={a.origin} />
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

function Matrice({ apps, envs }: { apps: MatrixApp[]; envs: EnvColumn[] }) {
  const narrow = useNarrow();
  const [aperti, setAperti] = useState<string[]>([]);
  const page = useFilteredPages(apps, (a) => [a.title, a.ref, ...a.services.map((s) => s.name)]);
  if (narrow)
    return (
      <>
        {page.controls}
        <Schede apps={page.items} envs={envs} />
      </>
    );
  const solo = apps.length === 1;
  return (
    <div className="overflow-x-auto" data-testid="matrice-ambienti">
      {page.controls}
      <table className="w-full border-collapse">
        <thead>
          <tr className="align-bottom">
            <th
              scope="col"
              className="sticky left-0 z-[1] border-b-2 border-rule bg-bg pr-4 pb-2 text-left text-[13px] font-semibold text-muted"
            >
              {tr("pannelli.amb.prodotto")}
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
                  {k ? <SommaGravi s={k} /> : <span className="text-muted">{tr("pannelli.amb.vuoto_env")}</span>}
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {page.items.map((a) => {
            const k = a.id || "senza";
            return (
              <Prodotto
                key={k}
                a={a}
                envs={envs}
                aperto={solo || aperti.includes(k)}
                onApri={() => setAperti((l) => (l.includes(k) ? l.filter((x) => x !== k) : [...l, k]))}
              />
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function AmbientiPage({ search, onSearch }: { search: AmbientiSearch; onSearch: (s: AmbientiSearch) => void }) {
  const { origine, setOrigine } = useOrigine({ soloPagina: !!search.app });
  const [mostra, setMostra] = useState(false);
  const [come, setCome] = useState(false);
  const f = { application: search.app, origin: origine || undefined };
  const q = useQuery({
    queryKey: ["devsecops", "env-matrix", f],
    queryFn: () => envApi.matrix(f),
    placeholderData: keepPreviousData,
    enabled: search.vista !== "installazioni",
  });
  const d = q.data;
  if (search.vista === "installazioni") {
    return (
      <Pannello title={tr("pannelli.ambienti")} testid="pannello-ambienti">
        <p className="m-0">
          <Link to="/devsecops/ambienti">{tr("pannelli.amb.torna")}</Link>
        </p>
        <Sezione title={tr("pannelli.amb.indirizzi")} note={tr("pannelli.amb.indirizzi.nota")}>
          <div className="pt-4">
            <ElencoInstallazioni />
          </div>
        </Sezione>
      </Pannello>
    );
  }
  const conProd = !!d?.envs.some((e) => e.production);
  const conAltri = !!d?.envs.some((e) => !e.production);
  // Aperta su un'applicazione precisa si vede tutto il suo percorso; altrimenti si parte dalla produzione.
  const tipo: Tipo = conProd && conAltri ? (search.tipo ?? (search.app ? "tutti" : "produzione")) : "tutti";
  const envs = (d?.envs ?? []).filter((e) => tipo === "tutti" || e.production === (tipo === "produzione"));
  const inVista = (d?.apps ?? [])
    .map((a) => ({ ...a, services: a.services.filter((s) => envs.some((e) => s.cells[e.name])) }))
    .filter((a) => a.services.length > 0);
  const quiete = inVista.filter((a) => a.services.every((s) => envs.every((e) => quieta(s.cells[e.name]))));
  // Se nessuno ha problemi non si nasconde niente: una pagina vuota non direbbe che cosa gira.
  const nascondi = !mostra && !search.app && quiete.length > 0 && quiete.length < inVista.length;
  const apps = nascondi ? inVista.filter((a) => !quiete.includes(a)) : inVista;
  const senza = (d?.apps ?? []).flatMap((a) =>
    a.services.filter((s) => Object.keys(s.cells).length === 0).map((s) => ({ a, s })),
  );
  const temp = tipo === "produzione" ? [] : (d?.temporary ?? []);
  return (
    <Pannello aiuto={tr("pannelli.amb.intro")} title={tr("pannelli.ambienti")} testid="pannello-ambienti">
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-end gap-x-5 gap-y-3">
          {conProd && conAltri && (
            <Scelta
              label={tr("pannelli.amb.quali")}
              value={tipo}
              onChange={(t) => onSearch({ ...search, tipo: t })}
              testid="ambienti-tipo"
              options={[
                { key: "produzione", label: tr("pannelli.amb.produzione") },
                { key: "altri", label: tr("pannelli.amb.altri") },
                { key: "tutti", label: tr("pannelli.amb.tutti") },
              ]}
            />
          )}
          <FiltroOrigine origine={origine} setOrigine={setOrigine} />
          {search.app && (
            <button type="button" className="btn py-1.5" onClick={() => onSearch({ ...search, app: undefined })}>
              {tr("pannelli.tutte_le_applicazioni")}
            </button>
          )}
        </div>
      </div>
      <div className="flex min-w-0 flex-col gap-3">
        <ErrorNote error={q.error} />
        {q.isPending && <Loading rows={6} />}
        {d && inVista.length === 0 && (
          <p className="m-0 max-w-[70ch] text-muted" data-testid="matrice-vuota">
            {search.app || origine || search.tipo ? (
              tr("pannelli.amb.vuoto_filtri")
            ) : (
              <>
                {tr("pannelli.amb.vuoto")}{" "}
                <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link>
              </>
            )}
          </p>
        )}
        {apps.length > 0 && <Matrice apps={apps} envs={envs} />}
        {(nascondi || (mostra && quiete.length > 0)) && (
          <p className="m-0">
            <button
              type="button"
              className="cursor-pointer border-0 bg-transparent p-0 text-left text-accent underline"
              onClick={() => setMostra((v) => !v)}
              data-testid="mostra-quiete"
            >
              {mostra ? tr("pannelli.amb.nascondi") : tr("pannelli.amb.mostra", { count: quiete.length })}
            </button>
          </p>
        )}
        {d?.truncated && <p className="m-0 text-[13.5px] text-flag">{tr("pannelli.troncato")}</p>}
        {d && d.envs.length > 0 && (
          <p className="m-0 text-[13.5px] text-muted">
            {tr("pannelli.amb.chi_lo_dice")}{" "}
            <button
              type="button"
              className="cursor-pointer border-0 bg-transparent p-0 text-accent underline"
              onClick={() => setCome(true)}
            >
              {tr("pannelli.amb.come")}
            </button>
            {". "}
            <Link to="/devsecops/ambienti" search={{ vista: "installazioni" }} data-testid="vai-installazioni">
              {tr("pannelli.amb.indirizzi")}
            </Link>
          </p>
        )}
      </div>
      {temp.length > 0 && (
        <Sezione
          title={tr("pannelli.amb.temporanei")}
          note={tr("pannelli.amb.temporanei.nota")}
          testid="ambienti-temporanei"
        >
          <table className="tab-schede">
            <thead>
              <tr>
                <th scope="col">{tr("ambienti.installazioni.ambiente")}</th>
                <th scope="col">{tr("pannelli.col.applicazione")}</th>
                <th scope="col">{tr("pannelli.amb.ramo")}</th>
                <th scope="col">{tr("pannelli.amb.ultimo_uso")}</th>
                <th scope="col">{tr("pannelli.col.scadenza")}</th>
                <th scope="col">
                  <span className="sr-only">{tr("pannelli.col.azione")}</span>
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
                        {tr(
                          t.forgotten === "branch"
                            ? "pannelli.amb.dimenticato.ramo"
                            : "pannelli.amb.dimenticato.scaduto",
                        )}
                      </span>
                    )}
                  </td>
                  <td data-l={tr("pannelli.col.applicazione")}>
                    <NomeServizio name={t.service} app={t.application_ref} />
                  </td>
                  <td data-l={tr("pannelli.amb.ramo")}>
                    {t.branch ? (
                      <Mono>{t.branch}</Mono>
                    ) : (
                      <span className="text-muted">{tr("pannelli.non_si_sa")}</span>
                    )}
                  </td>
                  <td data-l={tr("pannelli.amb.ultimo_uso")}>{quando(t.last_at)}</td>
                  <td data-l={tr("pannelli.col.scadenza")}>
                    {t.expires_at ? giorno(t.expires_at) : <span className="text-muted">{tr("pannelli.nessuna")}</span>}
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
      {(senza.length > 0 || (d?.no_data?.length ?? 0) > 0) && !search.tipo && (
        <p className="m-0 max-w-[90ch] text-muted" data-testid="non-installate">
          {tr("pannelli.amb.non_installate")}{" "}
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
                <Link to="/devsecops/applicazioni/$key" params={{ key: x.app }}>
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
        <Dialog title={tr("pannelli.amb.come.titolo")} onClose={() => setCome(false)} wide>
          <p className="m-0 text-[14px]">{tr("pannelli.amb.come.intro")}</p>
          <ol className="m-0 flex list-decimal flex-col gap-1.5 pl-5 text-[14px]">
            <li>{tr("pannelli.amb.come.1")}</li>
            <li>{tr("pannelli.amb.come.2")}</li>
            <li>{tr("pannelli.amb.come.3")}</li>
          </ol>
          <p className="m-0 text-[14px]">{tr("pannelli.amb.come.fine")}</p>
        </Dialog>
      )}
    </Pannello>
  );
}
