// DevSecOps, «Cruscotto» (/devsecops/dashboard): come sta ciò che gira, su tutte le applicazioni. In cima i numeri con
// il confronto di una settimana fa, poi l'andamento, la griglia area × ambiente, i rilasci e una riga per servizio.
// I filtri stanno nell'indirizzo e valgono per tutti i grafici: un clic su un numero o su una casella li cambia.
import { useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { SourceFilter, useSource, environmentName, needsProductionLabel } from "../../components/environments";
import {
  PERIODI,
  andamento,
  blocked,
  daAnalizzare,
  filtra,
  gruppi,
  perChange,
  perGravita,
  byInterval,
  weeklyCompliance,
  servizi,
  somma,
  type Cruscotto,
  type DashboardSearch,
  type Gruppo,
  type InstallationToday,
  type Solo,
} from "../../lib/dashboard";
import { tr } from "../../i18n/core";
import { fmtDate, fmtNumber } from "../../i18n/format";
import { panelsApi } from "../../api/panelsApi";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { ALTA, CRITICA, Colonne, Legenda, Linea } from "./charts";
import { Mono, Panel, Scelta, Sezione, giorno } from "./parts";
import { InstallationsTable } from "./InstallationsStatus";

const PRIMA = 20;
const USCITE = 8;

type Change = (next: Partial<DashboardSearch>) => void;

/** Un numero in cima. Si accende e filtra la tabella in fondo; `delta` è la differenza con sette giorni fa. */
function Perimetro({ items }: { items: InstallationToday[] }) {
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
        <Link to="/devsecops/environments" search={{ kind: "all" }}>
          {tr("testing.qa.installations")}
        </Link>
      </div>
      <div className="flex min-w-0 flex-col gap-1">
        <span className="text-[14px]">{tr("testing.qa.decisions")}</span>
        <Link to="/devsecops/vulnerabilities">{tr("testing.qa.queue")}</Link>
      </div>
    </section>
  );
}

function Numero({
  n,
  partial = false,
  label,
  delta,
  below,
  solo,
  search,
  cambia,
}: {
  n: number;
  partial?: boolean;
  label: string;
  delta?: number | null;
  below?: ReactNode;
  solo: Solo;
  search: DashboardSearch;
  cambia: Change;
}) {
  const lit = search.only === solo;
  return (
    <button
      type="button"
      aria-pressed={lit}
      onClick={() => cambia({ only: lit ? undefined : solo })}
      data-testid={`numero-${solo}`}
      className={`flex min-w-0 cursor-pointer flex-col items-start gap-0.5 border-0 border-t-4 bg-transparent px-0 pt-2.5 pb-1 text-left text-fg ${lit ? "border-accent" : "border-hair hover:border-fg"}`}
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
            ? tr("panels.cru.unknown_week")
            : delta === 0
              ? tr("panels.cru.same_week")
              : tr(delta > 0 ? "panels.cru.week_plus" : "panels.cru.week_minus", {
                  count: Math.abs(delta),
                })}
        </span>
      )}
      {below && <span className="text-[13px] text-muted">{below}</span>}
    </button>
  );
}

function Numbers({
  items,
  d,
  search,
  cambia,
}: {
  items: InstallationToday[];
  d: Cruscotto;
  search: DashboardSearch;
  cambia: Change;
}) {
  const s = somma(items);
  const crit = weeklyCompliance(items, "critical");
  const alte = weeklyCompliance(items, "high");
  const prod = items.filter((x) => x.production);
  const blocco = servizi(items, blocked);
  const stalled = servizi(items, (x) => x.stale);
  const withoutOutcome = servizi(items, (x) => x.checks === "none");
  const mai = items.filter((x) => !x.today).length;
  const vecchie = items.filter(daAnalizzare).length;
  const su = (c: typeof crit) =>
    c && c.su < s.analyzed ? tr("panels.cru.comparable", { n: c.su, totale: s.analyzed }) : undefined;
  return (
    <div className="grid grid-cols-2 gap-x-6 gap-y-5 md:grid-cols-3 xl:grid-cols-5" data-testid="numeri">
      <Numero
        partial={vecchie > 0}
        n={s.critical}
        label={tr("panels.cru.n.critiche")}
        delta={crit ? crit.diff : null}
        below={su(crit)}
        solo="critical"
        search={search}
        cambia={cambia}
      />
      <Numero
        partial={vecchie > 0}
        n={s.high}
        label={tr("panels.cru.n.high_pl")}
        delta={alte ? alte.diff : null}
        below={su(alte)}
        solo="high"
        search={search}
        cambia={cambia}
      />
      <Numero
        n={blocco}
        label={tr("panels.cru.n.controlli", { count: blocco })}
        delta={prod.length === items.length ? blocco - servizi(prod, (x) => x.week.blocking) : undefined}
        below={withoutOutcome > 0 ? tr("panels.cru.no_outcome", { count: withoutOutcome }) : undefined}
        solo="controls"
        search={search}
        cambia={cambia}
      />
      <Numero
        n={stalled}
        label={tr("panels.cru.n.stuckOnes", { count: stalled, giorni: d.stale_days })}
        delta={prod.length > 0 ? stalled - servizi(prod, (x) => x.week.stale) : undefined}
        solo="stalled"
        search={search}
        cambia={cambia}
      />
      <Numero
        n={vecchie}
        label={tr("panels.cru.n.analisi")}
        below={
          mai > 0
            ? tr("panels.cru.mai", { count: mai })
            : tr(vecchie > 0 ? "panels.cru.within" : "panels.cru.all_analyzed", { count: d.scan_days })
        }
        solo="analysis"
        search={search}
        cambia={cambia}
      />
    </div>
  );
}

function Trend({ items, d }: { items: InstallationToday[]; d: Cruscotto }) {
  const serie = useMemo(() => andamento(items, d.points.length), [items, d.points.length]);
  const primo = serie.findIndex((v) => v);
  const less = primo >= 0 && (serie[primo]?.analyzed ?? 0) < (serie[serie.length - 1]?.analyzed ?? 0);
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
        label={tr("panels.cru.trend_of", {
          che: titolo,
          da: fmtNumber(serie[primo]?.[che] ?? 0),
          a: fmtNumber(serie[serie.length - 1]?.[che] ?? 0),
        })}
        dettaglio={(i) =>
          serie[i] ? (
            <>
              {titolo}: {fmtNumber(serie[i][che])}
              <span className="block text-muted">{tr("panels.cru.analyzed_pl", { count: serie[i].analyzed })}</span>
            </>
          ) : (
            <span className="text-muted">{tr("panels.cru.no_data")}</span>
          )
        }
      />
    </div>
  );
  return (
    <Sezione
      title={tr("panels.cru.andamento")}
      note={
        less
          ? tr("panels.cru.trend_partial", {
              day: giorno(d.points[primo]),
              count: serie[primo]?.analyzed ?? 0,
              totale: serie[serie.length - 1]?.analyzed ?? 0,
            })
          : tr("panels.cru.trend_note")
      }
      testid="andamento"
    >
      {primo < 0 ? (
        <p className="mt-3 mb-0 text-muted">{tr("panels.cru.no_history")}</p>
      ) : (
        <>
          <div className="mt-4 grid grid-cols-1 gap-x-10 gap-y-6 lg:grid-cols-2">
            {una("critical", tr("panels.cru.critiche"), CRITICA)}
            {una("high", tr("panels.cru.high_pl"), ALTA)}
          </div>
          <details className="mt-3">
            <summary className="cursor-pointer text-[13.5px] text-accent">{tr("panels.cru.see_numbers")}</summary>
            <div className="mt-2 max-h-72 overflow-auto">
              <table className="tab-schede max-w-xl">
                <thead>
                  <tr>
                    <th scope="col">{tr("panels.cru.col.giorno")}</th>
                    <th scope="col">{tr("panels.cru.critiche")}</th>
                    <th scope="col">{tr("panels.cru.high_pl")}</th>
                    <th scope="col">{tr("panels.cru.col.analyzed_pl")}</th>
                  </tr>
                </thead>
                <tbody>
                  {d.points
                    .map(
                      (p, i) =>
                        serie[i] && (
                          <tr key={p}>
                            <td data-l={tr("panels.cru.col.giorno")}>{fmtDate(p)}</td>
                            <td data-l={tr("panels.cru.critiche")} className="tabular">
                              {fmtNumber(serie[i].critical)}
                            </td>
                            <td data-l={tr("panels.cru.high_pl")} className="tabular">
                              {fmtNumber(serie[i].high)}
                            </td>
                            <td data-l={tr("panels.cru.col.analyzed_pl")} className="tabular">
                              {serie[i].analyzed}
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
function Grid({
  d,
  items,
  per,
  search,
  cambia,
}: {
  d: Cruscotto;
  items: InstallationToday[];
  per: Gruppo;
  search: DashboardSearch;
  cambia: Change;
}) {
  const [tutte, setAll] = useState(false);
  // La griglia non si restringe per l'ambiente e per la riga scelti: servono per cambiarli.
  const righe = useMemo(
    () =>
      gruppi(
        filtra(items, search, ["env", "only", CAMPO[per]]),
        per,
        d.assets,
        tr(per === "asset" ? "panels.cru.no_asset" : "panels.cru.no_area"),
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
  const show = tutte ? righe : righe.slice(0, PRIMA);
  const opzioni: { key: Gruppo; label: string }[] = [
    { key: "area", label: tr("panels.cru.per.area") },
    ...(d.assets.length > 0 ? [{ key: "asset" as const, label: tr("panels.cru.per.asset") }] : []),
    { key: "app", label: tr("panels.cru.per.app") },
  ];
  return (
    <Sezione title={tr("panels.cru.griglia")} note={tr("panels.cru.grid_note")} testid="griglia">
      <div className="mt-3 mb-2">
        <Scelta
          label={tr("panels.cru.per")}
          value={per}
          options={opzioni}
          onChange={(v) => cambia({ by: v })}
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
                  {environmentName(e.name)}
                  {needsProductionLabel(e.name, e.production) && (
                    <span className="block font-normal">{tr("panels.env.produzione")}</span>
                  )}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {show.map((r, i) => (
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
                        <span className="sr-only">{tr("panels.env.does_not_run")}</span>
                      </td>
                    );
                  const lit = search[CAMPO[per]] === r.key && search.env === e.name;
                  const mai = c.n - c.analyzed;
                  return (
                    <td key={e.name} className="p-0">
                      <button
                        type="button"
                        aria-pressed={lit}
                        data-testid={`casella-${r.title}-${e.name}`}
                        disabled={per === "asset" && !r.key}
                        onClick={() =>
                          cambia(
                            lit ? { [CAMPO[per]]: undefined, env: undefined } : { [CAMPO[per]]: r.key, env: e.name },
                          )
                        }
                        style={
                          {
                            "--peso": c.critical + c.high > 0 ? 8 + 34 * Math.sqrt((c.critical + c.high) / max) : 0,
                          } as React.CSSProperties
                        }
                      >
                        {c.analyzed === 0 ? (
                          <span className="font-semibold">{tr("panels.never_analyzed")}</span>
                        ) : (
                          <span className="block tabular">
                            <b>{fmtNumber(c.critical)}</b> {tr("panels.cru.box_field.critiche", { count: c.critical })}
                            <span className="block">
                              <b>{fmtNumber(c.high)}</b> {tr("panels.cru.box_field.high_pl", { count: c.high })}
                            </span>
                          </span>
                        )}
                        {c.analyzed > 0 && mai > 0 && (
                          <span className="block text-[12.5px]">{tr("panels.cru.mai", { count: mai })}</span>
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
        <button type="button" className="btn mt-2 self-start" onClick={() => setAll((v) => !v)}>
          {tutte ? tr("panels.cru.show_less") : tr("panels.cru.show_all", { count: righe.length })}
        </button>
      )}
    </Sezione>
  );
}

/** Che cosa è uscito nel periodo, e insieme a che cosa: un change può portare più servizi. */
function Rilasci({ d, items }: { d: Cruscotto; items: InstallationToday[] }) {
  const chiavi = new Map(items.map((x) => [`${x.service_id} ${x.environment}`, x.service]));
  const arrivals = d.releases.filter((r) => chiavi.has(`${r.service_id} ${r.environment}`));
  const colonne = byInterval(arrivals, d.points);
  const uscite = perChange(arrivals);
  const passo = Math.round((new Date(d.points[1]).getTime() - new Date(d.points[0]).getTime()) / 86_400_000);
  return (
    <Sezione
      title={tr("panels.cru.rilasci")}
      note={
        arrivals.length > 0
          ? tr(passo > 1 ? "panels.cru.releases_note_days" : "panels.cru.releases_note", {
              count: arrivals.length,
              giorni: passo,
            })
          : undefined
      }
      testid="rilasci"
    >
      {arrivals.length === 0 ? (
        <p className="mt-3 mb-0 text-muted">{tr("panels.cru.releases_empty")}</p>
      ) : (
        <div className="mt-4 grid grid-cols-1 gap-x-10 gap-y-6 lg:grid-cols-2">
          <Colonne
            points={d.points}
            values={colonne}
            label={tr("panels.cru.releases_note", { count: arrivals.length })}
            dettaglio={(i) => tr("panels.cru.arrivals", { count: colonne[i] })}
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
                        <Link to="/releases/$id" params={{ id: r.release_id }} className="nome">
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
                      {tr("panels.and_others", { count: u.items.length - 6 })}
                    </span>
                  )}
                </span>
                <span className="text-[13px] whitespace-nowrap text-muted">{giorno(u.at)}</span>
              </li>
            ))}
            {uscite.length > USCITE && (
              <li className="pt-2">
                <Link to="/releases">{tr("panels.cru.all_releases")}</Link>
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
  search: DashboardSearch;
  onSearch: (next: DashboardSearch) => void;
}) {
  const { origine, setSource } = useSource();
  const giorni = search.days ?? 30;
  const q = useQuery({
    queryKey: ["pannelli", "cruscotto", giorni, "", origine],
    queryFn: () => panelsApi.cruscotto(giorni, { origin: origine || undefined }),
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
  });
  const [tutti, setTutti] = useState(false);
  const cambia: Change = (next) => onSearch({ ...search, ...next });
  const d = q.data;
  const tutte = d?.installs ?? [];
  // «solo» vale per la tabella: i numeri in cima restano interi, altrimenti non si potrebbe confrontarli.
  const { vista, righe } = useMemo(
    () => ({ vista: filtra(tutte, search, ["only"]), righe: filtra(tutte, search).sort(perGravita) }),
    [tutte, search],
  );
  const aree = useMemo(
    () =>
      [...new Map(tutte.map((x) => [x.team_id ?? "nessuna", x.team ?? tr("panels.cru.no_area")])).entries()].sort(
        (a, b) => a[1].localeCompare(b[1]),
      ),
    [tutte],
  );
  const per =
    search.by === "asset" && d && d.assets.length === 0 ? "area" : (search.by ?? (aree.length > 1 ? "area" : "app"));
  const attivi = !!(search.asset || search.area || search.env || search.app || search.only);
  const app = search.app ? tutte.find((x) => (x.application_ref ?? x.service_id) === search.app) : undefined;
  return (
    <Panel title={tr("panels.cruscotto")} testid="pannello-cruscotto">
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={6} />}
      {d && (
        <>
          <div className="flex flex-wrap items-end gap-x-4 gap-y-3" data-testid="filtri">
            {d.assets.length > 0 && (
              <label className="flex min-w-[170px] flex-col gap-1 max-md:w-full">
                <span className="label text-muted">{tr("panels.cru.filtro.asset")}</span>
                <Select
                  className="field py-1.5"
                  value={search.asset ?? ""}
                  onChange={(e) => cambia({ asset: e.target.value || undefined })}
                >
                  <option value="">{tr("panels.cru.filtro.tutti")}</option>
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
                <span className="label text-muted">{tr("panels.cru.filtro.area")}</span>
                <Select
                  className="field py-1.5"
                  value={search.area ?? ""}
                  onChange={(e) => cambia({ area: e.target.value || undefined })}
                >
                  <option value="">{tr("panels.cru.filtro.tutte")}</option>
                  {aree.map(([id, nome]) => (
                    <option key={id} value={id}>
                      {nome}
                    </option>
                  ))}
                </Select>
              </label>
            )}
            <label className="flex min-w-[170px] flex-col gap-1 max-md:w-full">
              <span className="label text-muted">{tr("panels.cru.filtro.ambiente")}</span>
              <Select
                className="field py-1.5"
                value={search.env ?? ""}
                onChange={(e) => cambia({ env: e.target.value || undefined })}
              >
                <option value="">{tr("panels.cru.filtro.produzione")}</option>
                <option value="tutti">{tr("panels.cru.filtro.tutti")}</option>
                {d.environments.map((e) => (
                  <option key={e.name} value={e.name}>
                    {e.name}
                  </option>
                ))}
              </Select>
            </label>
            <SourceFilter origine={origine} setSource={setSource} className="min-w-[170px] max-md:w-full" />
            <Scelta
              label={tr("panels.cru.periodo")}
              value={String(giorni)}
              options={PERIODI.map((g) => ({ key: String(g), label: tr(`panels.cru.periodo.${g}`) }))}
              onChange={(v) => cambia({ days: PERIODI.find((g) => String(g) === v) })}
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
                <span className="sr-only">{tr("panels.cru.drop")}</span>
              </button>
            )}
            {attivi && (
              <button
                type="button"
                className="btn py-1.5"
                onClick={() => onSearch({ by: search.by, days: search.days })}
                data-testid="togli-filtri"
              >
                {tr("panels.cru.drop_all")}
              </button>
            )}
          </div>
          {tutte.length === 0 ? (
            <p className="m-0 max-w-[70ch] text-muted">
              {/* L'origine si filtra sul server: con un'origine scelta l'elenco arriva vuoto anche se altre versioni ci sono. */}
              {origine ? (
                tr("panels.cru.nessuna")
              ) : (
                <>
                  {tr("panels.cru.vuoto")} <Link to="/settings/links">{tr("panels.how_to_connect")}</Link>
                </>
              )}
            </p>
          ) : (
            <>
              {vista.length === 0 ? (
                <p className="m-0 text-muted" data-testid="nessuna">
                  {tr("panels.cru.nessuna")}
                </p>
              ) : (
                <>
                  <Perimetro items={vista} />
                  <Numbers items={vista} d={d} search={search} cambia={cambia} />
                  <Trend items={vista} d={d} />
                </>
              )}
              <Grid d={d} items={tutte} per={per} search={search} cambia={cambia} />
              {vista.length > 0 && (
                <>
                  <Sezione
                    title={search.only ? tr(`panels.cru.solo.${search.only}`) : tr("panels.cru.one_by_one")}
                    note={<Legenda rilascio />}
                    testid="uno-per-uno"
                  >
                    {righe.length === 0 ? (
                      <p className="mt-3 mb-0 text-muted">{tr("panels.cru.nessuna")}</p>
                    ) : (
                      <InstallationsTable items={tutti ? righe : righe.slice(0, PRIMA)} testid="tabella-servizi" />
                    )}
                    {righe.length > PRIMA && (
                      <button type="button" className="btn mt-3 self-start" onClick={() => setTutti((v) => !v)}>
                        {tutti ? tr("panels.cru.show_less") : tr("panels.cru.show_all", { count: righe.length })}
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
    </Panel>
  );
}
