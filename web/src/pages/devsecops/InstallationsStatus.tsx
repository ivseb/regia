// Ogni installazione con la versione che gira, le vulnerabilità di oggi, com'erano al rilascio e quando è stata
// analizzata. È la tabella del cruscotto (una riga per servizio) e della scheda di un'applicazione (una riga per
// ambiente); sotto, per l'applicazione, i rami con dove girano. Si aggiorna da sola ogni minuto.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { blocked, perGravita, type InstallationToday } from "../../lib/dashboard";
import { tr } from "../../i18n/core";
import { fmtNumber } from "../../i18n/format";
import { panelsApi, type Ramo } from "../../api/panelsApi";
import { ErrorNote, Loading } from "../../components/ui";
import { SeverityBar, Legenda, Lineetta } from "./charts";
import { Azione, Severe, Mono, ServiceName, Sezione, giorno, gravi, quando } from "./parts";
import { Difference, PipelineOutcome, DoOnBranch, BranchName } from "./Development";
import { environmentName, needsProductionLabel } from "../../components/environments";

const coppia = (c: number, h: number) => `${fmtNumber(c)} / ${fmtNumber(h)}`;

/** Com'era la stessa versione al rilascio: le CVE escono anche dopo, senza che il codice cambi. */
function FromRelease({ x }: { x: InstallationToday }) {
  if (!x.today || !x.at_release) return null;
  const d = x.today.critical + x.today.high - x.at_release.critical - x.at_release.high;
  if (d === 0 && x.today.critical + x.today.high === 0) return null;
  const prima = gravi(x.at_release.critical, x.at_release.high) || tr("panels.cru.none_severe");
  return (
    <span className="block text-[13px]">
      {d > 0 ? (
        <b className="text-danger">{tr("panels.cru.exits_after", { count: d })}</b>
      ) : d < 0 ? (
        <span className="text-ok">{tr("panels.cru.less_than_release", { count: -d })}</span>
      ) : (
        <span className="text-muted">{tr("panels.cru.same_as_release")}</span>
      )}
      {d !== 0 && <span className="text-muted"> {tr("panels.cru.at_release", { gravi: prima })}</span>}
    </span>
  );
}

function AgainstProduction({ x }: { x: InstallationToday }) {
  const v = x.versus;
  if (!v) return null;
  if (v.same) return <span className="block text-[13px] text-muted">{tr("panels.cru.same_as_production")}</span>;
  return (
    <span className="block text-[13px]">
      <span className="text-muted">{tr("panels.cru.in_production_there_is", { version: v.version })} </span>
      {!v.known ? (
        <span className="text-muted">{tr("panels.cru.not_comparable")}</span>
      ) : v.added + v.fixed === 0 ? (
        <span className="text-muted">{tr("panels.cru.same_ones")}</span>
      ) : (
        <>
          {v.fixed > 0 && <span className="text-ok">{tr("panels.cru.closes_n", { count: v.fixed })}</span>}
          {v.fixed > 0 && v.added > 0 && ", "}
          {v.added > 0 && <b className="text-danger">{tr("panels.cru.ne_porta", { count: v.added })}</b>}
        </>
      )}
    </span>
  );
}

/** Quando è stata analizzata la versione che gira: i numeri valgono per quel giorno. */
function Analisi({ x }: { x: InstallationToday }) {
  if (!x.scanned_at) return <span className="text-muted">{tr("panels.cru.no_analysis")}</span>;
  return (
    <span className={x.old_scan ? "font-semibold text-flag" : ""}>
      {x.old_scan ? tr("panels.cru.old_analysis", { day: giorno(x.scanned_at) }) : quando(x.scanned_at)}
    </span>
  );
}

export function InstallationsTable({
  items,
  byEnvironment,
  testid,
}: {
  items: InstallationToday[];
  byEnvironment?: boolean;
  testid: string;
}) {
  const max = Math.max(
    1,
    ...items.map((x) =>
      Math.max(
        (x.today?.critical ?? 0) + (x.today?.high ?? 0),
        (x.at_release?.critical ?? 0) + (x.at_release?.high ?? 0),
      ),
    ),
  );
  const moreServices = new Set(items.map((x) => x.service_id)).size > 1;
  const col = {
    dove: tr(byEnvironment ? "panels.cru.col.ambiente" : "panels.cru.col.servizio"),
    versione: tr("panels.cru.col.versione"),
    oggi: tr("panels.cru.col.oggi"),
    storia: tr("panels.cru.col.storia"),
    controlli: tr("panels.cru.col.controlli"),
    analisi: tr("panels.cru.col.analisi"),
  };
  return (
    <table className="tab-schede" data-testid={testid}>
      <thead>
        <tr>
          <th scope="col" className="w-[18%]">
            {col.dove}
          </th>
          <th scope="col" className="w-[20%]">
            {col.versione}
          </th>
          <th scope="col" className="w-[28%]">
            {col.oggi}
          </th>
          <th scope="col">{col.storia}</th>
          <th scope="col">{col.controlli}</th>
          <th scope="col">{col.analisi}</th>
        </tr>
      </thead>
      <tbody>
        {items.map((x) => (
          <tr key={x.service_id + x.environment_id} data-testid={`stato-${x.service}-${x.environment}`}>
            <td className="intera">
              {byEnvironment ? (
                <>
                  <b>{environmentName(x.environment)}</b>
                  <span className="block text-[13px] text-muted">
                    {[
                      needsProductionLabel(x.environment, x.production) ? tr("panels.env.produzione") : "",
                      moreServices ? x.service : "",
                    ]
                      .filter(Boolean)
                      .join(", ")}
                  </span>
                </>
              ) : (
                <>
                  <ServiceName name={x.service} app={x.application_ref} title={x.application} origin={x.origin} />
                  <span className="block text-[13px] text-muted">
                    {[x.application && x.application !== x.service ? x.application : "", x.environment]
                      .filter(Boolean)
                      .join(", ")}
                  </span>
                </>
              )}
            </td>
            <td data-l={col.versione}>
              <span className="min-w-0">
                {x.release_id ? (
                  <Link
                    to="/releases/$id"
                    params={{ id: x.release_id }}
                    className="nome"
                    title={tr("releases.open_release")}
                  >
                    <Mono>{x.version}</Mono>
                  </Link>
                ) : (
                  <Mono>{x.version}</Mono>
                )}
                <span className={`block text-[13px] ${x.stale ? "font-semibold text-flag" : "text-muted"}`}>
                  {x.stale
                    ? tr("panels.cru.stuck_since", { count: x.days })
                    : tr("panels.cru.dal", { day: giorno(x.since) })}
                </span>
                {x.change && (
                  <span className="block text-[13px] text-muted">
                    {[x.change, x.change_title].filter(Boolean).join(", ")}
                  </span>
                )}
                {x.approved_by && (
                  <span className="block text-[13px] text-muted">
                    {tr("panels.cru.approved_by", { name: x.approved_by })}
                  </span>
                )}
                {x.waiting && (
                  <span className="block text-[13px] font-semibold text-flag">
                    {tr("panels.cru.pending", { version: x.waiting })}
                  </span>
                )}
              </span>
            </td>
            <td data-l={col.oggi}>
              <span className="min-w-0">
                <Severe analyzed={!!x.today} critical={x.today?.critical ?? 0} high={x.today?.high ?? 0} />
                {x.today && x.today.kev > 0 && (
                  <span className="block text-[13px] font-semibold text-danger" title={tr("vulnerabilities.kev.title")}>
                    {tr("environments.matrice.kev", { count: x.today.kev })}
                  </span>
                )}
                {x.today &&
                  x.today.critical + x.today.high + (x.at_release?.critical ?? 0) + (x.at_release?.high ?? 0) > 0 && (
                    <SeverityBar v={x.today} max={max} prima={x.at_release} />
                  )}
                {x.today && x.today.critical + x.today.high > 0 && (
                  <span className="block text-[13px] text-muted" title={tr("panels.cru.strati_title")}>
                    {tr("panels.cru.strati", {
                      image: coppia(x.today.image.critical, x.today.image.high),
                      app: coppia(x.today.app.critical, x.today.app.high),
                    })}
                  </span>
                )}
                {x.today && x.today.medium + x.today.low > 0 && byEnvironment && (
                  <span className="block text-[13px] text-muted">
                    {tr("panels.cru.low_averages", { medium: fmtNumber(x.today.medium), low: fmtNumber(x.today.low) })}
                  </span>
                )}
                <FromRelease x={x} />
                <AgainstProduction x={x} />
              </span>
            </td>
            <td data-l={col.storia}>
              <Lineetta
                series={x.series}
                label={tr("panels.cru.history_of", { name: `${x.service}, ${x.environment}` })}
              />
            </td>
            <td data-l={col.controlli} className="corta">
              <span className="min-w-0">
                <span
                  className={
                    blocked(x)
                      ? "font-semibold text-danger"
                      : x.checks === "warn"
                        ? "text-flag"
                        : x.checks === "ok"
                          ? "text-ok"
                          : "text-muted"
                  }
                >
                  {tr(`panels.cru.controlli.${x.checks}`)}
                </span>
                {x.runtimes.map((r) => (
                  <span
                    key={r.name + r.version}
                    className={`block text-[13px] ${r.unsupported ? "font-semibold text-danger" : "text-muted"}`}
                  >
                    {r.name} {r.version}
                    {r.unsupported && ` ${tr("panels.cru.out_of_support")}`}
                  </span>
                ))}
              </span>
            </td>
            <td data-l={col.analisi} className="corta">
              <span className="min-w-0">
                <Analisi x={x} />
                {(byEnvironment || !x.today || x.old_scan) && (
                  <span className="mt-1.5 block">
                    <Azione r={{ kind: "rescan", service: x.service_id, environment: x.environment_id }} />
                  </span>
                )}
              </span>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** Dove gira il ramo, o che cosa manca perché giri. */
function Rilasciato({ b }: { b: Ramo }) {
  return (
    <>
      {b.runs.map((r) => (
        <span key={r.environment + r.version} className="block">
          {environmentName(r.environment)}: <Mono>{r.version}</Mono>
          {r.exact && <span className="text-[13px] text-ok"> {tr("panels.cru.ramo.aggiornato")}</span>}
          {r.temporary && <span className="text-[13px] text-muted"> {tr("panels.cru.ramo.temporary")}</span>}
        </span>
      ))}
      {b.runs.length === 0 && (
        <span className="text-muted">
          {b.released
            ? tr("panels.cru.ramo.pubblicata", { version: b.released, day: giorno(b.released_at) })
            : tr("panels.cru.ramo.does_not_run")}
        </span>
      )}
      {b.unreleased > 0 && (
        <span className="block text-[13px] font-semibold text-flag">
          {tr("panels.cru.ramo.to_release", { count: b.unreleased })}
        </span>
      )}
    </>
  );
}

function TabellaRami({ rami }: { rami: Ramo[] }) {
  const col = {
    ramo: tr("panels.dev.col.ramo"),
    dove: tr("panels.cru.col.released"),
    sicurezza: tr("panels.cru.col.oggi"),
    pipeline: tr("panels.dev.col.pipeline"),
    analisi: tr("panels.cru.col.analisi"),
  };
  return (
    <table className="tab-schede" data-testid="stato-rami">
      <thead>
        <tr>
          <th scope="col" className="w-[25%]">
            {col.ramo}
          </th>
          <th scope="col" className="w-[21%]">
            {col.dove}
          </th>
          <th scope="col" className="w-[17%]">
            {col.sicurezza}
          </th>
          <th scope="col">{col.pipeline}</th>
          <th scope="col">{col.analisi}</th>
          <th scope="col">
            <span className="sr-only">{tr("panels.col.azione")}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {rami.map((b) => (
          <tr key={b.id} data-testid={`ramo-${b.ref}`}>
            <td className="intera">
              <BranchName b={b} />
            </td>
            <td data-l={col.dove}>
              <span className="min-w-0">
                <Rilasciato b={b} />
              </span>
            </td>
            <td data-l={col.sicurezza}>
              <span className="min-w-0">
                <Severe analyzed={b.vulns.analyzed} critical={b.vulns.critical} high={b.vulns.high} />
                {b.vulns.version ? (
                  <span className="block text-[13px] text-muted">
                    {tr("panels.dev.of_version", { version: b.vulns.version })}
                  </span>
                ) : (
                  b.vulns.analyzed &&
                  b.vulns.base && (
                    <span className="block text-[13px]">
                      <Difference v={b.vulns} />
                    </span>
                  )
                )}
              </span>
            </td>
            <td data-l={col.pipeline}>
              <span className="min-w-0">
                <PipelineOutcome p={b.pipeline} />
                <span className="block text-[13px] text-muted">
                  {tr("panels.per.last_job", { quando: quando(b.last_at) })}
                </span>
              </span>
            </td>
            <td data-l={col.analisi}>
              {b.vulns.scanned_at ? (
                <span className="whitespace-nowrap">{quando(b.vulns.scanned_at)}</span>
              ) : (
                <span className="text-muted">{tr("panels.cru.no_analysis")}</span>
              )}
            </td>
            <td className="fai">
              <DoOnBranch b={b} />
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** Nella scheda di un'applicazione: che cosa gira in ogni ambiente e a che punto è ogni ramo, sempre aggiornato. */
export function ApplicationStatus({ application }: { application: string }) {
  const d = useQuery({
    queryKey: ["pannelli", "cruscotto", 30, application],
    queryFn: () => panelsApi.cruscotto(30, { application }),
    refetchInterval: 60_000,
  });
  const p = useQuery({
    queryKey: ["pannelli", "percorso", application],
    queryFn: () => panelsApi.percorsi(application),
    refetchInterval: 60_000,
  });
  const ordine = new Map((d.data?.environments ?? []).map((e, i) => [e.name, i]));
  const items = [...(d.data?.installs ?? [])].sort(
    (a, b) =>
      Number(b.production) - Number(a.production) ||
      (ordine.get(b.environment) ?? 0) - (ordine.get(a.environment) ?? 0) ||
      perGravita(a, b),
  );
  const conRami = (p.data?.items ?? []).filter((s) => s.branches.length > 0);
  return (
    <>
      <Sezione
        title={tr("panels.cru.runs_now")}
        note={items.length > 0 ? <Legenda rilascio /> : undefined}
        testid="stato-applicazione"
      >
        <ErrorNote error={d.error} />
        {d.isPending && <Loading rows={3} />}
        {d.data &&
          (items.length > 0 ? (
            <InstallationsTable items={items} byEnvironment testid="stato-installazioni" />
          ) : (
            <p className="mt-3 mb-0 max-w-[80ch] text-muted">{tr("panels.cru.runs_empty")}</p>
          ))}
      </Sezione>
      {p.error && <ErrorNote error={p.error} />}
      {conRami.map((s) => (
        <Sezione
          key={s.service_id}
          title={
            (p.data?.items.length ?? 0) > 1 ? tr("panels.cru.rami_di", { name: s.service }) : tr("panels.cru.rami")
          }
          testid={`rami-di-${s.service}`}
        >
          <TabellaRami rami={s.branches} />
        </Sezione>
      ))}
    </>
  );
}
