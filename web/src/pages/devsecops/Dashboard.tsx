// DevSecOps, «Cruscotto» (/devsecops/cruscotto): come sta ciò che gira, su tutte le applicazioni. In cima i numeri con
// il confronto di una settimana fa, poi l'andamento, la griglia area × ambiente, i rilasci e una riga per servizio.
// I filtri stanno nell'indirizzo e valgono per tutti i grafici: un clic su un numero o su una casella li cambia.
import { useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { FiltroOrigine, useOrigine, nomeAmbiente, serveEtichettaProduzione } from "../../environments";
import {
  PERIODI,
  andamento,
  bloccata,
  daAnalizzare,
  filtra,
  gruppi,
  perChange,
  perGravita,
  perIntervallo,
  rispettoASettimana,
  servizi,
  somma,
  type Cruscotto,
  type CruscottoSearch,
  type Gruppo,
  type InstallazioneOggi,
  type Solo,
} from "../../dashboard";
import { tr } from "../../i18n/core";
import { fmtDate, fmtNumber } from "../../i18n/format";
import { pannelliApi } from "../../panelsApi";
import { Select } from "../../select";
import { ErrorNote, Loading } from "../../ui";
import { ALTA, CRITICA, Colonne, Legenda, Linea } from "./charts";
import { Mono, Pannello, Scelta, Sezione, giorno } from "./parts";
import { TabellaInstallazioni } from "./InstallationsStatus";

const PRIMA = 20;
const USCITE = 8;

type Cambia = (next: Partial<CruscottoSearch>) => void;

/** Un numero in cima. Si accende e filtra la tabella in fondo; `delta` è la differenza con sette giorni fa. */
function Perimetro({ items }: { items: InstallazioneOggi[] }) {
  const absent = items.filter((x) => !x.today).length;
  const old = items.filter((x) => x.today && x.old_scan).length;
  return (
    <section
      className="grid gap-3 rounded border border-rule bg-sel/30 p-4 md:grid-cols-2"
      data-testid="perimetro-ambienti"
    >
      <div className="flex min-w-0 flex-col gap-1">
        <strong>
          {tr("testing.qa.coverage", {
            services: new Set(items.map((i) => i.service_id)).size,
            n: items.length,
            env: new Set(items.map((i) => i.environment_id)).size,
          })}
        </strong>
        <span>{tr("testing.qa.fresh", { n: items.length - absent - old, total: items.length })}</span>
        {absent + old > 0 && <span className="text-flag">{tr("testing.qa.unknown", { old, absent })}</span>}
        <Link to="/devsecops/ambienti" search={{ tipo: "tutti" }}>
          {tr("testing.qa.installations")}
        </Link>
      </div>
      <div className="flex min-w-0 flex-col gap-1">
        <span className="text-[14px]">{tr("testing.qa.decisions")}</span>
        <Link to="/devsecops/vulnerabilita">{tr("testing.qa.queue")}</Link>
      </div>
    </section>
  );
}

function Numero({
  n,
  partial = false,
  label,
  delta,
  sotto,
  solo,
  search,
  cambia,
}: {
  n: number;
  partial?: boolean;
  label: string;
  delta?: number | null;
  sotto?: ReactNode;
  solo: Solo;
  search: CruscottoSearch;
  cambia: Cambia;
}) {
  const acceso = search.solo === solo;
  return (
    <button
      type="button"
      aria-pressed={acceso}
      onClick={() => cambia({ solo: acceso ? undefined : solo })}
      data-testid={`numero-${solo}`}
      className={`flex min-w-0 cursor-pointer flex-col items-start gap-0.5 border-0 border-t-4 bg-transparent px-0 pt-2.5 pb-1 text-left text-fg ${acceso ? "border-accent" : "border-hair hover:border-fg"}`}
    >
      <span className={`text-[34px] leading-none font-bold ${n > 0 ? "" : partial ? "text-flag" : "text-ok"}`}>
        {partial && n === 0 ? "—" : fmtNumber(n)}
      </span>
      <span className="font-semibold">{label}</span>
      {delta !== undefined && (
        <span
          className={`text-[13px] ${delta ? (delta > 0 ? "font-semibold text-danger" : "font-semibold text-ok") : "text-muted"}`}
        >
          {delta === null
            ? tr("pannelli.cru.settimana_ignota")
            : delta === 0
              ? tr("pannelli.cru.settimana_uguale")
              : tr(delta > 0 ? "pannelli.cru.settimana_piu" : "pannelli.cru.settimana_meno", {
                  count: Math.abs(delta),
                })}
        </span>
      )}
      {sotto && <span className="text-[13px] text-muted">{sotto}</span>}
    </button>
  );
}

function Numeri({
  items,
  d,
  search,
  cambia,
}: {
  items: InstallazioneOggi[];
  d: Cruscotto;
  search: CruscottoSearch;
  cambia: Cambia;
}) {
  const s = somma(items);
  const crit = rispettoASettimana(items, "critical");
  const alte = rispettoASettimana(items, "high");
  const prod = items.filter((x) => x.production);
  const blocco = servizi(items, bloccata);
  const fermi = servizi(items, (x) => x.stale);
  const senzaEsito = servizi(items, (x) => x.checks === "none");
  const mai = items.filter((x) => !x.today).length;
  const vecchie = items.filter(daAnalizzare).length;
  const su = (c: typeof crit) =>
    c && c.su < s.analizzate ? tr("pannelli.cru.confrontabili", { n: c.su, totale: s.analizzate }) : undefined;
  return (
    <div className="grid grid-cols-2 gap-x-6 gap-y-5 md:grid-cols-3 xl:grid-cols-5" data-testid="numeri">
      <Numero
        partial={vecchie > 0}
        n={s.critical}
        label={tr("pannelli.cru.n.critiche")}
        delta={crit ? crit.diff : null}
        sotto={su(crit)}
        solo="critiche"
        search={search}
        cambia={cambia}
      />
      <Numero
        partial={vecchie > 0}
        n={s.high}
        label={tr("pannelli.cru.n.alte")}
        delta={alte ? alte.diff : null}
        sotto={su(alte)}
        solo="alte"
        search={search}
        cambia={cambia}
      />
      <Numero
        n={blocco}
        label={tr("pannelli.cru.n.controlli", { count: blocco })}
        delta={prod.length === items.length ? blocco - servizi(prod, (x) => x.week.blocking) : undefined}
        sotto={senzaEsito > 0 ? tr("pannelli.cru.senza_esito", { count: senzaEsito }) : undefined}
        solo="controlli"
        search={search}
        cambia={cambia}
      />
      <Numero
        n={fermi}
        label={tr("pannelli.cru.n.fermi", { count: fermi, giorni: d.stale_days })}
        delta={prod.length > 0 ? fermi - servizi(prod, (x) => x.week.stale) : undefined}
        solo="fermi"
        search={search}
        cambia={cambia}
      />
      <Numero
        n={vecchie}
        label={tr("pannelli.cru.n.analisi")}
        sotto={
          mai > 0
            ? tr("pannelli.cru.mai", { count: mai })
            : tr(vecchie > 0 ? "pannelli.cru.entro" : "pannelli.cru.tutte_analizzate", { count: d.scan_days })
        }
        solo="analisi"
        search={search}
        cambia={cambia}
      />
    </div>
  );
}

function Andamento({ items, d }: { items: InstallazioneOggi[]; d: Cruscotto }) {
  const serie = useMemo(() => andamento(items, d.points.length), [items, d.points.length]);
  const primo = serie.findIndex((v) => v);
  const meno = primo >= 0 && (serie[primo]?.analizzate ?? 0) < (serie[serie.length - 1]?.analizzate ?? 0);
  const una = (che: "critical" | "high", titolo: string, color: string) => (
    <div className="min-w-0">
      <h3 className="mb-1.5 flex items-center gap-2">
        <span aria-hidden="true" className="inline-block size-2.5" style={{ background: color }} />
        {titolo}
      </h3>
      <Linea
        points={d.points}
        values={serie.map((v) => (v ? v[che] : null))}
        color={color}
        testid={`andamento-${che}`}
        label={tr("pannelli.cru.andamento_di", {
          che: titolo,
          da: fmtNumber(serie[primo]?.[che] ?? 0),
          a: fmtNumber(serie[serie.length - 1]?.[che] ?? 0),
        })}
        dettaglio={(i) =>
          serie[i] ? (
            <>
              {titolo}: {fmtNumber(serie[i][che])}
              <span className="block text-muted">{tr("pannelli.cru.analizzate", { count: serie[i].analizzate })}</span>
            </>
          ) : (
            <span className="text-muted">{tr("pannelli.cru.senza_dati")}</span>
          )
        }
      />
    </div>
  );
  return (
    <Sezione
      title={tr("pannelli.cru.andamento")}
      note={
        meno
          ? tr("pannelli.cru.andamento_parziale", {
              day: giorno(d.points[primo]),
              count: serie[primo]?.analizzate ?? 0,
              totale: serie[serie.length - 1]?.analizzate ?? 0,
            })
          : tr("pannelli.cru.andamento_nota")
      }
      testid="andamento"
    >
      {primo < 0 ? (
        <p className="mt-3 mb-0 text-muted">{tr("pannelli.cru.senza_storia")}</p>
      ) : (
        <>
          <div className="mt-4 grid grid-cols-1 gap-x-10 gap-y-6 lg:grid-cols-2">
            {una("critical", tr("pannelli.cru.critiche"), CRITICA)}
            {una("high", tr("pannelli.cru.alte"), ALTA)}
          </div>
          <details className="mt-3">
            <summary className="cursor-pointer text-[13.5px] text-accent">{tr("pannelli.cru.vedi_numeri")}</summary>
            <div className="mt-2 max-h-72 overflow-auto">
              <table className="tab-schede max-w-xl">
                <thead>
                  <tr>
                    <th scope="col">{tr("pannelli.cru.col.giorno")}</th>
                    <th scope="col">{tr("pannelli.cru.critiche")}</th>
                    <th scope="col">{tr("pannelli.cru.alte")}</th>
                    <th scope="col">{tr("pannelli.cru.col.analizzate")}</th>
                  </tr>
                </thead>
                <tbody>
                  {d.points
                    .map(
                      (p, i) =>
                        serie[i] && (
                          <tr key={p}>
                            <td data-l={tr("pannelli.cru.col.giorno")}>{fmtDate(p)}</td>
                            <td data-l={tr("pannelli.cru.critiche")} className="tabular">
                              {fmtNumber(serie[i].critical)}
                            </td>
                            <td data-l={tr("pannelli.cru.alte")} className="tabular">
                              {fmtNumber(serie[i].high)}
                            </td>
                            <td data-l={tr("pannelli.cru.col.analizzate")} className="tabular">
                              {serie[i].analizzate}
                            </td>
                          </tr>
                        ),
                    )
                    .reverse()}
                </tbody>
              </table>
            </div>
          </details>
        </>
      )}
    </Sezione>
  );
}

const CAMPO: Record<Gruppo, "area" | "asset" | "app"> = { area: "area", asset: "asset", app: "app" };

/** Area, asset o applicazione per riga, ambienti in colonna. Il colore più carico è la casella con più critiche e alte. */
function Griglia({
  d,
  items,
  per,
  search,
  cambia,
}: {
  d: Cruscotto;
  items: InstallazioneOggi[];
  per: Gruppo;
  search: CruscottoSearch;
  cambia: Cambia;
}) {
  const [tutte, setTutte] = useState(false);
  // La griglia non si restringe per l'ambiente e per la riga scelti: servono per cambiarli.
  const righe = useMemo(
    () =>
      gruppi(
        filtra(items, search, ["env", "solo", CAMPO[per]]),
        per,
        d.assets,
        tr(per === "asset" ? "pannelli.cru.senza_asset" : "pannelli.cru.senza_area"),
      ),
    [items, search, per, d.assets],
  );
  // La produzione per prima: su un telefono si vede senza scorrere.
  const ambienti = [...d.environments].sort((a, b) => Number(b.production) - Number(a.production));
  const caselle = righe.map((r) =>
    ambienti.map((e) => {
      const v = r.items.filter((x) => x.environment === e.name);
      return v.length > 0 ? somma(v) : null;
    }),
  );
  const max = Math.max(1, ...caselle.flat().map((c) => (c ? c.critical + c.high : 0)));
  const mostra = tutte ? righe : righe.slice(0, PRIMA);
  const opzioni: { key: Gruppo; label: string }[] = [
    { key: "area", label: tr("pannelli.cru.per.area") },
    ...(d.assets.length > 0 ? [{ key: "asset" as const, label: tr("pannelli.cru.per.asset") }] : []),
    { key: "app", label: tr("pannelli.cru.per.app") },
  ];
  return (
    <Sezione title={tr("pannelli.cru.griglia")} note={tr("pannelli.cru.griglia_nota")} testid="griglia">
      <div className="mt-3 mb-2">
        <Scelta
          label={tr("pannelli.cru.per")}
          value={per}
          options={opzioni}
          onChange={(v) => cambia({ per: v })}
          testid="griglia-per"
        />
      </div>
      <div className="relative overflow-x-auto">
        <table className="griglia-calda w-full">
          <thead>
            <tr>
              <th scope="col">
                <span className="sr-only">{opzioni.find((o) => o.key === per)?.label}</span>
              </th>
              {ambienti.map((e) => (
                <th
                  key={e.name}
                  scope="col"
                  className="min-w-[120px] px-2.5 py-1 text-left text-[12.5px] font-semibold text-muted"
                >
                  {nomeAmbiente(e.name)}
                  {serveEtichettaProduzione(e.name, e.production) && (
                    <span className="block font-normal">{tr("pannelli.amb.produzione")}</span>
                  )}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {mostra.map((r, i) => (
              <tr key={r.key}>
                <th
                  scope="row"
                  className="max-w-[260px] min-w-[130px] py-1 pr-3 text-left font-semibold [overflow-wrap:anywhere]"
                >
                  {r.title}
                </th>
                {ambienti.map((e, j) => {
                  const c = caselle[i][j];
                  if (!c)
                    return (
                      <td key={e.name} className="px-2.5 text-muted">
                        <span aria-hidden="true">–</span>
                        <span className="sr-only">{tr("pannelli.amb.non_gira")}</span>
                      </td>
                    );
                  const acceso = search[CAMPO[per]] === r.key && search.env === e.name;
                  const mai = c.n - c.analizzate;
                  return (
                    <td key={e.name} className="p-0">
                      <button
                        type="button"
                        aria-pressed={acceso}
                        data-testid={`casella-${r.title}-${e.name}`}
                        disabled={per === "asset" && !r.key}
                        onClick={() =>
                          cambia(
                            acceso ? { [CAMPO[per]]: undefined, env: undefined } : { [CAMPO[per]]: r.key, env: e.name },
                          )
                        }
                        style={
                          {
                            "--peso": c.critical + c.high > 0 ? 8 + 34 * Math.sqrt((c.critical + c.high) / max) : 0,
                          } as React.CSSProperties
                        }
                      >
                        {c.analizzate === 0 ? (
                          <span className="font-semibold">{tr("pannelli.mai_analizzata")}</span>
                        ) : (
                          <span className="block tabular">
                            <b>{fmtNumber(c.critical)}</b> {tr("pannelli.cru.casella.critiche", { count: c.critical })}
                            <span className="block">
                              <b>{fmtNumber(c.high)}</b> {tr("pannelli.cru.casella.alte", { count: c.high })}
                            </span>
                          </span>
                        )}
                        {c.analizzate > 0 && mai > 0 && (
                          <span className="block text-[12.5px]">{tr("pannelli.cru.mai", { count: mai })}</span>
                        )}
                      </button>
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {righe.length > PRIMA && (
        <button type="button" className="btn mt-2 self-start" onClick={() => setTutte((v) => !v)}>
          {tutte ? tr("pannelli.cru.mostra_meno") : tr("pannelli.cru.mostra_tutte", { count: righe.length })}
        </button>
      )}
    </Sezione>
  );
}

/** Che cosa è uscito nel periodo, e insieme a che cosa: un change può portare più servizi. */
function Rilasci({ d, items }: { d: Cruscotto; items: InstallazioneOggi[] }) {
  const chiavi = new Map(items.map((x) => [`${x.service_id} ${x.environment}`, x.service]));
  const arrivi = d.releases.filter((r) => chiavi.has(`${r.service_id} ${r.environment}`));
  const colonne = perIntervallo(arrivi, d.points);
  const uscite = perChange(arrivi);
  const passo = Math.round((new Date(d.points[1]).getTime() - new Date(d.points[0]).getTime()) / 86_400_000);
  return (
    <Sezione
      title={tr("pannelli.cru.rilasci")}
      note={
        arrivi.length > 0
          ? tr(passo > 1 ? "pannelli.cru.rilasci_nota_giorni" : "pannelli.cru.rilasci_nota", {
              count: arrivi.length,
              giorni: passo,
            })
          : undefined
      }
      testid="rilasci"
    >
      {arrivi.length === 0 ? (
        <p className="mt-3 mb-0 text-muted">{tr("pannelli.cru.rilasci_vuoto")}</p>
      ) : (
        <div className="mt-4 grid grid-cols-1 gap-x-10 gap-y-6 lg:grid-cols-2">
          <Colonne
            points={d.points}
            values={colonne}
            label={tr("pannelli.cru.rilasci_nota", { count: arrivi.length })}
            dettaglio={(i) => tr("pannelli.cru.arrivi", { count: colonne[i] })}
            testid="colonne-rilasci"
          />
          <ul className="m-0 list-none p-0">
            {uscite.slice(0, USCITE).map((u) => (
              <li
                key={u.key}
                className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 border-b border-hair py-2 first:pt-0"
                data-testid="uscita"
              >
                <span className="min-w-0">
                  {u.change && (
                    <b className="block [overflow-wrap:anywhere]">
                      {u.change}
                      {u.title && `, ${u.title}`}
                    </b>
                  )}
                  {u.items.slice(0, 6).map((r) => (
                    <span key={r.service_id + r.version + r.environment} className="mr-3 inline-block text-[13.5px]">
                      {chiavi.get(`${r.service_id} ${r.environment}`)}{" "}
                      {r.release_id ? (
                        <Link to="/rilasci/$id" params={{ id: r.release_id }} className="nome">
                          <Mono>{r.version}</Mono>
                        </Link>
                      ) : (
                        <Mono>{r.version}</Mono>
                      )}
                      {u.items.some((y) => y.service_id === r.service_id && y.environment !== r.environment) && (
                        <span className="text-muted"> {r.environment}</span>
                      )}
                    </span>
                  ))}
                  {u.items.length > 6 && (
                    <span className="text-[13.5px] text-muted">
                      {tr("pannelli.e_altri", { count: u.items.length - 6 })}
                    </span>
                  )}
                </span>
                <span className="text-[13px] whitespace-nowrap text-muted">{giorno(u.at)}</span>
              </li>
            ))}
            {uscite.length > USCITE && (
              <li className="pt-2">
                <Link to="/rilasci">{tr("pannelli.cru.tutti_i_rilasci")}</Link>
              </li>
            )}
          </ul>
        </div>
      )}
    </Sezione>
  );
}

export function CruscottoPage({
  search,
  onSearch,
}: {
  search: CruscottoSearch;
  onSearch: (next: CruscottoSearch) => void;
}) {
  const { origine, setOrigine } = useOrigine();
  const giorni = search.giorni ?? 30;
  const q = useQuery({
    queryKey: ["pannelli", "cruscotto", giorni, "", origine],
    queryFn: () => pannelliApi.cruscotto(giorni, { origin: origine || undefined }),
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
  });
  const [tutti, setTutti] = useState(false);
  const cambia: Cambia = (next) => onSearch({ ...search, ...next });
  const d = q.data;
  const tutte = d?.installs ?? [];
  // «solo» vale per la tabella: i numeri in cima restano interi, altrimenti non si potrebbe confrontarli.
  const { vista, righe } = useMemo(
    () => ({ vista: filtra(tutte, search, ["solo"]), righe: filtra(tutte, search).sort(perGravita) }),
    [tutte, search],
  );
  const aree = useMemo(
    () =>
      [...new Map(tutte.map((x) => [x.team_id ?? "nessuna", x.team ?? tr("pannelli.cru.senza_area")])).entries()].sort(
        (a, b) => a[1].localeCompare(b[1]),
      ),
    [tutte],
  );
  const per =
    search.per === "asset" && d && d.assets.length === 0 ? "area" : (search.per ?? (aree.length > 1 ? "area" : "app"));
  const attivi = !!(search.asset || search.area || search.env || search.app || search.solo);
  const app = search.app ? tutte.find((x) => (x.application_ref ?? x.service_id) === search.app) : undefined;
  return (
    <Pannello title={tr("pannelli.cruscotto")} testid="pannello-cruscotto">
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={6} />}
      {d && (
        <>
          <div className="flex flex-wrap items-end gap-x-4 gap-y-3" data-testid="filtri">
            {d.assets.length > 0 && (
              <label className="flex min-w-[170px] flex-col gap-1 max-md:w-full">
                <span className="label text-muted">{tr("pannelli.cru.filtro.asset")}</span>
                <Select
                  className="field py-1.5"
                  value={search.asset ?? ""}
                  onChange={(e) => cambia({ asset: e.target.value || undefined })}
                >
                  <option value="">{tr("pannelli.cru.filtro.tutti")}</option>
                  {d.assets.map((a) => (
                    <option key={a.ref} value={a.ref}>
                      {a.title}
                    </option>
                  ))}
                </Select>
              </label>
            )}
            {aree.length > 1 && (
              <label className="flex min-w-[170px] flex-col gap-1 max-md:w-full">
                <span className="label text-muted">{tr("pannelli.cru.filtro.area")}</span>
                <Select
                  className="field py-1.5"
                  value={search.area ?? ""}
                  onChange={(e) => cambia({ area: e.target.value || undefined })}
                >
                  <option value="">{tr("pannelli.cru.filtro.tutte")}</option>
                  {aree.map(([id, nome]) => (
                    <option key={id} value={id}>
                      {nome}
                    </option>
                  ))}
                </Select>
              </label>
            )}
            <label className="flex min-w-[170px] flex-col gap-1 max-md:w-full">
              <span className="label text-muted">{tr("pannelli.cru.filtro.ambiente")}</span>
              <Select
                className="field py-1.5"
                value={search.env ?? ""}
                onChange={(e) => cambia({ env: e.target.value || undefined })}
              >
                <option value="">{tr("pannelli.cru.filtro.produzione")}</option>
                <option value="tutti">{tr("pannelli.cru.filtro.tutti")}</option>
                {d.environments.map((e) => (
                  <option key={e.name} value={e.name}>
                    {e.name}
                  </option>
                ))}
              </Select>
            </label>
            <FiltroOrigine origine={origine} setOrigine={setOrigine} className="min-w-[170px] max-md:w-full" />
            <Scelta
              label={tr("pannelli.cru.periodo")}
              value={String(giorni)}
              options={PERIODI.map((g) => ({ key: String(g), label: tr(`pannelli.cru.periodo.${g}`) }))}
              onChange={(v) => cambia({ giorni: PERIODI.find((g) => String(g) === v) })}
              testid="periodo"
            />
            {app && (
              <button
                type="button"
                className="btn py-1.5"
                onClick={() => cambia({ app: undefined })}
                data-testid="togli-app"
              >
                {app.application ?? app.service} <span aria-hidden="true">×</span>
                <span className="sr-only">{tr("pannelli.cru.togli")}</span>
              </button>
            )}
            {attivi && (
              <button
                type="button"
                className="btn py-1.5"
                onClick={() => onSearch({ per: search.per, giorni: search.giorni })}
                data-testid="togli-filtri"
              >
                {tr("pannelli.cru.togli_tutti")}
              </button>
            )}
          </div>
          {d.truncated && <p className="m-0 text-muted">{tr("pannelli.troncato")}</p>}
          {tutte.length === 0 ? (
            <p className="m-0 max-w-[70ch] text-muted">
              {tr("pannelli.cru.vuoto")} <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link>
            </p>
          ) : (
            <>
              {vista.length === 0 ? (
                <p className="m-0 text-muted" data-testid="nessuna">
                  {tr("pannelli.cru.nessuna")}
                </p>
              ) : (
                <>
                  <Perimetro items={vista} />
                  <Numeri items={vista} d={d} search={search} cambia={cambia} />
                  <Andamento items={vista} d={d} />
                </>
              )}
              <Griglia d={d} items={tutte} per={per} search={search} cambia={cambia} />
              {vista.length > 0 && (
                <>
                  <Sezione
                    title={search.solo ? tr(`pannelli.cru.solo.${search.solo}`) : tr("pannelli.cru.uno_per_uno")}
                    note={<Legenda rilascio />}
                    testid="uno-per-uno"
                  >
                    {righe.length === 0 ? (
                      <p className="mt-3 mb-0 text-muted">{tr("pannelli.cru.nessuna")}</p>
                    ) : (
                      <TabellaInstallazioni items={tutti ? righe : righe.slice(0, PRIMA)} testid="tabella-servizi" />
                    )}
                    {righe.length > PRIMA && (
                      <button type="button" className="btn mt-3 self-start" onClick={() => setTutti((v) => !v)}>
                        {tutti
                          ? tr("pannelli.cru.mostra_meno")
                          : tr("pannelli.cru.mostra_tutte", { count: righe.length })}
                      </button>
                    )}
                  </Sezione>
                  <Rilasci d={d} items={vista} />
                </>
              )}
            </>
          )}
        </>
      )}
    </Pannello>
  );
}
