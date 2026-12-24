// Il gate nelle pagine dei rilasci: «Bloccato dal gate di produzione: perché»,
// con i motivi e il collegamento alla regola, e «Andato avanti senza il via libera pieno», che dice in chiaro
// chi ha accettato (un override, il gate in avviso, la pipeline che non ha atteso). Il server risponde
// in devsecops/gate_release.go; i motivi sono quelli del pannello del gate (ReasonList).
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useQueries } from "@tanstack/react-query";
import { gateBatches, gateIndex, type GateCoverage } from "./releaseGateChecks";
import { gateApi, type GateAccepted, type GateReason, type ReleaseGate, type ReleaseGateItem } from "../../api/gateApi";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { ReasonList } from "./GateReasons";
import { environmentName } from "../../components/environments";
import { useFirst } from "./First";

/** I lotti sono indipendenti. Un errore non cancella i blocchi degli altri lotti. */
export function useReleaseGate(items: ReleaseGateItem[]) {
  const batches = gateBatches(items);
  const responses = useQueries({
    queries: batches.map((batch) => ({
      queryKey: ["gate-rilascio", batch],
      queryFn: () => gateApi.releaseGates(batch),
      staleTime: 30_000,
      retry: false,
    })),
  });
  return gateIndex(
    batches,
    responses.map((q) => ({
      data: q.data,
      status: q.isFetching ? "pending" : q.status,
      refetch: q.refetch,
    })),
  );
}

/** Visibile anche a rilascio chiuso. L'avanzamento delle installazioni non dice se il gate ha risposto.
 * `told`: che il gate lo ferma è già scritto accanto, con il perché. */
export function GateStatus({ coverage, told }: { coverage: GateCoverage; told?: boolean }) {
  const t = useT();
  const { checks, gates, pending, unavailable, noPolicy, unrecorded, blocked, warning } = coverage;
  if (!checks.length) return null;
  const done = gates.length - unrecorded;
  const complete = done === checks.length;
  return (
    <span
      role="status"
      aria-atomic="true"
      data-testid="gate-copertura"
      className="flex min-w-0 flex-wrap items-baseline gap-x-2 text-[13px]"
    >
      {blocked && !told && (
        <b className="text-flag" data-testid="rilascio-bloccato-gate">
          {t("releases.gate.tag")}
        </b>
      )}
      {pending > 0 && <span data-testid="gate-attesa">{t("releases.gate.pending", { count: pending })}</span>}
      {unavailable > 0 && (
        <b className="text-flag" data-testid="gate-indisponibile">
          {t("releases.gate.unavailable", { count: unavailable })}
        </b>
      )}
      {noPolicy > 0 && (
        <span className="text-muted" data-testid="gate-senza-regole">
          {t("releases.gate.noPolicy", { count: noPolicy })}
        </span>
      )}
      {unrecorded > 0 && <b className="text-flag">{t("releases.gate.unrecorded", { count: unrecorded })}</b>}
      {!blocked && warning && <b className="text-flag">{t("releases.gate.warning")}</b>}
      {complete && !blocked && !warning && (
        <b className="text-ok">
          {t(gates.every((g) => g.installed) ? "releases.gate.recorded" : "releases.gate.passed")}
        </b>
      )}
      {checks.length > 1 && (
        <span className="text-muted">{t("releases.gate.coverage", { done, total: checks.length })}</span>
      )}
    </span>
  );
}

function DestinazioniGate({ coverage }: { coverage: GateCoverage }) {
  const t = useT();
  const { checks, retry } = coverage;
  const missing = checks.filter((c) => c.status !== "evaluated" && c.status !== "pending");
  if (!missing.length) return null;
  return (
    <section className="flex min-w-0 flex-col items-start gap-2 text-[13px]">
      <details className="max-w-full [overflow-wrap:anywhere]" open={missing.length <= 3}>
        <summary className="cursor-pointer font-semibold">{t("releases.gate.missing")}</summary>
        <ul className="mt-1 mb-0 pl-5">
          {missing.map(({ item, status }) => (
            <li key={item.check_id}>
              {[item.service || item.application, item.version, item.environment && environmentName(item.environment)]
                .filter(Boolean)
                .join(" · ")}
              {" — "}
              {t(
                status === "no_policy"
                  ? "releases.gate.noPolicyDetail"
                  : status === "incomplete"
                    ? "releases.gate.incomplete"
                    : "releases.gate.unavailableDetail",
              )}
            </li>
          ))}
        </ul>
      </details>
      {retry && (
        <button type="button" className="btn touch-44" data-testid="gate-riprova" onClick={retry}>
          {t("releases.gate.retry")}
        </button>
      )}
    </section>
  );
}

/** Le versioni del rilascio che il gate ha fermato, o che sono andate avanti senza il suo via libera pieno. */
export function GateDelRilascio({
  coverage,
  showApp = false,
  summary = false,
}: {
  coverage: GateCoverage;
  showApp?: boolean;
  summary?: boolean;
}) {
  const { gates, canConfigure } = coverage;
  const t = useT();
  // Un rilascio può avere centinaia di destinazioni: di ogni elenco si leggono le prime, le altre a richiesta.
  const stop = gates.filter((g) => g.blocked);
  const stopShown = useFirst(stop, 3);
  const planned = gates.filter((g) => !g.installed && (g.accepted || g.result === "warn"));
  const plannedShown = useFirst(planned, 3);
  const avanti = gates.filter((g) => g.installed && g.accepted);
  const avantiShown = useFirst(avanti, 5);
  const blockedTitle = stop.every((g) => g.production)
    ? t("releases.gate.bloccato")
    : t("releases.gate.environmentBlock");
  // una versione già in produzione non si valuta «adesso»: si dice che cosa rispose il gate quando fu installata.
  const installedOnes = gates.filter((g) => g.recorded && !g.accepted);
  const installedShown = useFirst(installedOnes, 5);
  if (
    !coverage.checks.length ||
    (!summary &&
      !coverage.unavailable &&
      !coverage.noPolicy &&
      stop.length === 0 &&
      planned.length === 0 &&
      avanti.length === 0 &&
      installedOnes.length === 0)
  )
    return null;
  const nome = (g: (typeof gates)[number]) =>
    showApp ? [g.application.title, g.service, g.version].filter(Boolean).join(" · ") : g.version;
  return (
    <div className="flex min-w-0 flex-col gap-4 [overflow-wrap:anywhere]" data-testid="gate-rilascio">
      {summary && !(coverage.blocked && coverage.checks.length === 1) && <GateStatus coverage={coverage} told />}
      <DestinazioniGate coverage={coverage} />
      {stop.length > 0 && (
        <section
          className="flex min-w-0 flex-col gap-2 border-l-2 border-flag pl-3"
          aria-label={blockedTitle}
          data-testid="gate-bloccato"
        >
          <h3 className="m-0 text-[15px] font-bold text-flag">{blockedTitle}</h3>
          {stopShown.items.map((g) => (
            <div key={g.check_id} className="flex min-w-0 flex-col gap-1.5">
              <p className="m-0 text-[13px]">
                <span className="font-semibold">{nome(g)}</span>
                <span className="text-muted"> · {t("releases.gate.in", { env: environmentName(g.environment) })}</span>
                {g.mode !== "block" && (
                  <span className="text-muted"> · {t("releases.gate.modo", { mode: g.mode })}</span>
                )}
              </p>
              <GateReasons reasons={g.reasons.filter((r) => r.status === "fail")} />
              <p className="m-0 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
                <Link
                  to="/e/$key"
                  params={{ key: g.application.key }}
                  search={{ tab: "gate" }}
                  className="touch-44 max-md:inline-flex max-md:items-center"
                  data-testid="gate-apri-pannello"
                >
                  {g.can_override ? t("releases.gate.requestOverride") : t("releases.gate.openPanel")}
                </Link>
                {canConfigure && (
                  <Link
                    to="/settings/gate"
                    className="touch-44 max-md:inline-flex max-md:items-center"
                    data-testid="gate-apri-regola"
                  >
                    {t("releases.gate.openTheRule", { env: environmentName(g.environment) })}
                  </Link>
                )}
              </p>
            </div>
          ))}
          {stopShown.more}
        </section>
      )}
      {planned.length > 0 && (
        <section
          className="flex min-w-0 flex-col gap-1.5 border-l-2 border-flag pl-3"
          aria-label={t("releases.gate.preview")}
          data-testid="gate-anteprima"
        >
          <h3 className="m-0 text-[14px] font-semibold">{t("releases.gate.preview")}</h3>
          {plannedShown.items.map((g) => (
            <div key={g.check_id} className="flex flex-col gap-1 text-[13px]">
              <p className="m-0">
                <strong>
                  {nome(g)} · {environmentName(g.environment)}
                </strong>{" "}
                {!g.accepted || g.accepted.how === "warn" ? (
                  t("releases.gate.previewWarn")
                ) : (
                  <Chi a={g.accepted} env={environmentName(g.environment)} />
                )}
              </p>
              {g.reasons.length > 0 && <GateReasons reasons={g.reasons} />}
            </div>
          ))}
          {plannedShown.more}
        </section>
      )}
      {avanti.length > 0 && (
        <section
          className="flex min-w-0 flex-col gap-1.5"
          aria-label={t("releases.gate.avanti")}
          data-testid="gate-andato-avanti"
        >
          <h3 className="m-0 text-[13px] font-semibold">{t("releases.gate.avanti")}</h3>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
            {avantiShown.items.map((g) => (
              <li key={g.check_id} data-how={g.accepted!.how}>
                <span className="font-semibold">
                  {nome(g)} · {environmentName(g.environment)}
                </span>
                : <Chi a={g.accepted!} env={environmentName(g.environment)} />
              </li>
            ))}
          </ul>
          {avantiShown.more}
        </section>
      )}
      {installedOnes.length > 0 && (
        <>
          <ul
            className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]"
            aria-label={t("releases.gate.installata.titolo")}
            data-testid="gate-installata"
          >
            {installedShown.items.map((g) => (
              <li key={g.check_id}>
                <span className="font-semibold">
                  {nome(g)} · {environmentName(g.environment)}
                </span>
                : <Recorded g={g} />
              </li>
            ))}
          </ul>
          {installedShown.more}
        </>
      )}
    </div>
  );
}

/** «Installata il … con CHG-8, gate superato»: la decisione registrata, non la valutazione di adesso. */
export function Recorded({ g }: { g: Pick<ReleaseGate, "recorded"> }) {
  const t = useT();
  const r = g.recorded!;
  const esito = r.overridden
    ? t("releases.gate.installata.esito.override")
    : r.outcome === "pass"
      ? t("releases.gate.installata.esito.pass")
      : r.outcome === "warn"
        ? t("releases.gate.installata.esito.warn")
        : t("releases.gate.installata.esito.fail");
  return (
    <>
      {t("releases.gate.installata", {
        when: fmtDateTime(r.at),
        change: r.change ? t("releases.gate.installata.change", { change: r.change }) : "",
        esito,
      })}
    </>
  );
}

/** Sintesi, i primi tre motivi e il resto dietro «Tutti i motivi (N)»: il riquadro non cresce con le regole mancate. */
const MOTIVI_IN_VISTA = 3;
function GateReasons({ reasons }: { reasons: GateReason[] }) {
  const t = useT();
  const [tutti, setTutti] = useState(false);
  const resto = reasons.length - MOTIVI_IN_VISTA;
  return (
    <>
      <p className="m-0 text-[13px] text-muted" data-testid="gate-sintesi">
        {t("releases.gate.sintesi", { count: reasons.length })}
      </p>
      <ReasonList reasons={tutti ? reasons : reasons.slice(0, MOTIVI_IN_VISTA)} />
      {resto > 0 && (
        <button
          type="button"
          className="btn min-h-[44px] w-fit justify-center py-1 text-[12.5px] md:min-h-0"
          aria-expanded={tutti}
          data-testid="gate-tutti-motivi"
          onClick={() => setTutti((v) => !v)}
        >
          {tutti ? t("releases.gate.fewerReasons") : t("releases.gate.allReasons", { count: reasons.length })}
        </button>
      )}
    </>
  );
}

/** Chi ha accettato, in una frase: «override chiesto da X, approvato da Y il …». */
function Chi({ a, env }: { a: GateAccepted; env: string }) {
  const t = useT();
  const quando = a.at ? t("releases.gate.il", { when: fmtDateTime(a.at) }) : "";
  switch (a.how) {
    case "override":
      return (
        <>
          {t("releases.gate.chi.override", {
            by: a.by || t("releases.gate.someone"),
            approvato: a.approved_by?.length ? a.approved_by.join(", ") : t("releases.gate.someone"),
            when: quando,
          })}
          {a.reason && <span className="text-muted"> {t("releases.gate.chi.motivo", { reason: a.reason })}</span>}
        </>
      );
    case "warn":
      return <>{t("releases.gate.chi.warn", { env })}</>;
    case "ignored":
      return <>{t("releases.gate.chi.ignored", { when: quando })}</>;
    default:
      return <>{t("releases.gate.chi.noDecision", { env })}</>;
  }
}
