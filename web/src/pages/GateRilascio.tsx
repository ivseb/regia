// Il gate nelle pagine dei rilasci (verifica di usabilità K12 e L31): «Bloccato dal gate di produzione: perché»,
// con i motivi e il collegamento alla regola, e «Andato avanti senza il via libera pieno», che dice in chiaro
// chi ha accettato (un override, il gate in avviso, la pipeline che non ha atteso). Il server risponde
// in devsecops/gate_rilascio.go; i motivi sono quelli del pannello del gate (ReasonList).
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { gateApi, type GateAccepted, type GateReason, type ReleaseGate, type ReleaseGateItem } from "../gateApi";
import { useT } from "../i18n/react";
import { fmtDateTime } from "../i18n/format";
import { ReasonList } from "./GatePanel";
import { nomeAmbiente } from "../ambienti";

/** Lo stato del gate delle versioni di un rilascio. Senza versioni da chiedere (o `enabled` falso) non chiama il server. */
export function useGateRilascio(items: ReleaseGateItem[], enabled = true) {
  const asked = items.filter((i) => i.application && i.version);
  return useQuery({
    queryKey: ["gate-rilascio", asked],
    queryFn: () => gateApi.releaseGates(asked),
    enabled: enabled && asked.length > 0,
    staleTime: 30_000,
  });
}

/** Questo rilascio è fermo al gate: almeno una versione bloccata e non superata da un override. */
export const bloccato = (gates: ReleaseGate[] | undefined): boolean => !!gates?.some((g) => g.blocked);

/** Le versioni del rilascio che il gate ha fermato, o che sono andate avanti senza il suo via libera pieno. */
export function GateDelRilascio({ gates, canConfigure, showApp = false }: { gates: ReleaseGate[]; canConfigure: boolean; showApp?: boolean }) {
  const t = useT();
  const stop = gates.filter((g) => g.blocked);
  const planned = gates.filter(g => !g.installed && g.accepted);
  const avanti = gates.filter(g => g.installed && g.accepted);
  const blockedTitle = stop.every(g => g.production)
    ? t("rilasci.gate.bloccato") : t("rilasci.gate.environmentBlock");
  // L28: una versione già in produzione non si valuta «adesso»: si dice che cosa rispose il gate quando fu installata.
  const installate = gates.filter((g) => g.recorded && !g.accepted);
  if (stop.length === 0 && planned.length === 0 && avanti.length === 0 && installate.length === 0) return null;
  const nome = (g: ReleaseGate) => (showApp ? `${g.application.title} ${g.version}` : g.version);
  return (
    <div className="flex min-w-0 flex-col gap-4" data-testid="gate-rilascio">
      {stop.length > 0 && (
        <section className="flex min-w-0 flex-col gap-2 border-l-2 border-flag pl-3" aria-label={blockedTitle} data-testid="gate-bloccato">
          <h3 className="m-0 text-[15px] font-bold text-flag">{blockedTitle}</h3>
          {stop.map((g) => (
            <div key={`${g.application.id}|${g.version}|${g.environment}`} className="flex min-w-0 flex-col gap-1.5">
              <p className="m-0 text-[13px]">
                <span className="font-semibold">{nome(g)}</span>
                <span className="text-muted"> · {t("rilasci.gate.in", { env: nomeAmbiente(g.environment) })}</span>
                {g.mode !== "block" && <span className="text-muted"> · {t("rilasci.gate.modo", { mode: g.mode })}</span>}
              </p>
              <MotiviDelGate reasons={g.reasons.filter((r) => r.status === "fail")} />
              <p className="m-0 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
                <Link to="/e/$key" params={{ key: g.application.key }} search={{ scheda: "gate" }} data-testid="gate-apri-pannello">{g.can_override ? t("rilasci.gate.chiediOverride") : t("rilasci.gate.apriPannello")}</Link>
                {canConfigure && <Link to="/configurazione/gate" data-testid="gate-apri-regola">{t("rilasci.gate.apriRegola", { env: nomeAmbiente(g.environment) })}</Link>}
              </p>
            </div>
          ))}
        </section>
      )}
      {planned.length > 0 && (
        <section className="flex min-w-0 flex-col gap-1.5 border-l-2 border-flag pl-3" aria-label={t("rilasci.gate.preview")} data-testid="gate-anteprima">
          <h3 className="m-0 text-[14px] font-semibold">{t("rilasci.gate.preview")}</h3>
          {planned.map(g => (
            <div key={`${g.application.id}|${g.version}|${g.environment}`} className="flex flex-col gap-1 text-[13px]">
              <p className="m-0"><strong>{nome(g)} · {nomeAmbiente(g.environment)}</strong>{" "}
                {g.accepted!.how === "warn" ? t("rilasci.gate.previewWarn") : <Chi a={g.accepted!} env={nomeAmbiente(g.environment)} />}
              </p>
              {g.reasons.length > 0 && <MotiviDelGate reasons={g.reasons} />}
            </div>
          ))}
        </section>
      )}
      {avanti.length > 0 && (
        <section className="flex min-w-0 flex-col gap-1.5" aria-label={t("rilasci.gate.avanti")} data-testid="gate-andato-avanti">
          <h3 className="m-0 text-[13px] font-semibold">{t("rilasci.gate.avanti")}</h3>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
            {avanti.map((g) => (
              <li key={`${g.application.id}|${g.version}|${g.environment}`} data-how={g.accepted!.how}>
                <span className="font-semibold">{nome(g)}</span>: <Chi a={g.accepted!} env={nomeAmbiente(g.environment)} />
              </li>
            ))}
          </ul>
        </section>
      )}
      {installate.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]" aria-label={t("rilasci.gate.installata.titolo")} data-testid="gate-installata">
          {installate.map((g) => (
            <li key={`${g.application.id}|${g.version}|${g.environment}`}>
              <span className="font-semibold">{nome(g)}</span>: <Registrata g={g} />
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** «Installata il … con CHG-8, gate superato»: la decisione registrata, non la valutazione di adesso. */
export function Registrata({ g }: { g: Pick<ReleaseGate, "recorded"> }) {
  const t = useT();
  const r = g.recorded!;
  const esito = r.overridden ? t("rilasci.gate.installata.esito.override") : r.outcome === "pass" ? t("rilasci.gate.installata.esito.pass") : r.outcome === "warn" ? t("rilasci.gate.installata.esito.warn") : t("rilasci.gate.installata.esito.fail");
  return <>{t("rilasci.gate.installata", { when: fmtDateTime(r.at), change: r.change ? t("rilasci.gate.installata.change", { change: r.change }) : "", esito })}</>;
}

/** Sintesi, i primi tre motivi e il resto dietro «Tutti i motivi (N)»: il riquadro non cresce con le regole mancate. */
const MOTIVI_IN_VISTA = 3;
function MotiviDelGate({ reasons }: { reasons: GateReason[] }) {
  const t = useT();
  const [tutti, setTutti] = useState(false);
  const resto = reasons.length - MOTIVI_IN_VISTA;
  return (
    <>
      <p className="m-0 text-[13px] text-muted" data-testid="gate-sintesi">{t("rilasci.gate.sintesi", { count: reasons.length })}</p>
      <ReasonList reasons={tutti ? reasons : reasons.slice(0, MOTIVI_IN_VISTA)} />
      {resto > 0 && (
        <button type="button" className="btn min-h-[44px] w-fit justify-center py-1 text-[12.5px] md:min-h-0" aria-expanded={tutti} data-testid="gate-tutti-motivi" onClick={() => setTutti((v) => !v)}>
          {tutti ? t("rilasci.gate.menoMotivi") : t("rilasci.gate.tuttiMotivi", { count: reasons.length })}
        </button>
      )}
    </>
  );
}

/** Chi ha accettato, in una frase: «override chiesto da X, approvato da Y il …». */
function Chi({ a, env }: { a: GateAccepted; env: string }) {
  const t = useT();
  const quando = a.at ? t("rilasci.gate.il", { when: fmtDateTime(a.at) }) : "";
  switch (a.how) {
    case "override":
      return (
        <>
          {t("rilasci.gate.chi.override", { by: a.by || t("rilasci.gate.qualcuno"), approvato: a.approved_by?.length ? a.approved_by.join(", ") : t("rilasci.gate.qualcuno"), when: quando })}
          {a.reason && <span className="text-muted"> {t("rilasci.gate.chi.motivo", { reason: a.reason })}</span>}
        </>
      );
    case "warn":
      return <>{t("rilasci.gate.chi.warn", { env })}</>;
    case "ignored":
      return <>{t("rilasci.gate.chi.ignored", { when: quando })}</>;
    default:
      return <>{t("rilasci.gate.chi.noDecision", { env })}</>;
  }
}
