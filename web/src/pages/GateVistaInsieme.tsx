// «Gate di produzione: che cosa controlla» (verifica di usabilità, A6): in un posto solo ciò che
// decide se un rilascio passa: le regole del gate, i controlli che la pipeline deve fare per classe
// di applicazione, le scadenze delle vulnerabilità e chi approva gli override. Sola lettura: ogni
// blocco rimanda alla pagina in cui si modifica.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { polApi, MODE_NAME, type Mode, type PolicyClass, type PolicyState } from "../policyApi";
import { vulnApi, type Policy as VulnPolicy, type Sev } from "../vulnApi";
import type { GateConfig, GatePolicy } from "../gateApi";
import { SectionTitle } from "../ui";
import { useT } from "../i18n/react";
import { envLabel, modeName, registraNomiDati, ruleLine, ruleName } from "./gateConfigModel";

const SEVS: Sev[] = ["critical", "high", "medium", "low"];

export function GateVistaInsieme({ cfg, env }: { cfg: GateConfig; env: string | null }) {
  registraNomiDati(cfg.facts);
  const t = useT();
  const pipeline = useQuery({ queryKey: ["pol-policy"], queryFn: polApi.policy, retry: false });
  const vuln = useQuery({ queryKey: ["vuln-config"], queryFn: vulnApi.config, retry: false });
  const policy = env ? cfg.policies.find((p) => p.environment === env) : undefined;
  return (
    <section
      className="flex min-w-0 flex-col gap-4"
      aria-label={t("configurazione.gatevista.titolo")}
      data-testid="gate-vista"
    >
      <SectionTitle>{t("configurazione.gatevista.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("configurazione.gatevista.intro")}</p>
      <div className="grid min-w-0 grid-cols-1 gap-x-8 gap-y-6 lg:grid-cols-2">
        <Blocco
          titolo={t("configurazione.gatevista.regole", { env: env ? envLabel(env) : "" })}
          link={<a href="#gate-regole">{t("configurazione.gatevista.modificaQui")}</a>}
        >
          <RegoleDelGate policy={policy} env={env} />
        </Blocco>
        <Blocco
          titolo={t("configurazione.gatevista.pipeline")}
          link={<Link to="/configurazione/devsecops/politica">{t("configurazione.gatevista.modificaPipeline")}</Link>}
        >
          {pipeline.data ? <PipelinePerClasse state={pipeline.data} /> : <Vuoto query={pipeline} />}
        </Blocco>
        <Blocco
          titolo={t("configurazione.gatevista.vulnerabilita")}
          link={<Link to="/configurazione/vulnerabilita">{t("configurazione.gatevista.modificaVuln")}</Link>}
        >
          {vuln.data ? <SoglieVuln policy={vuln.data.policy} gate={policy} /> : <Vuoto query={vuln} />}
        </Blocco>
        <Blocco
          titolo={t("configurazione.gatevista.approva")}
          link={<a href="#gate-approvatori">{t("configurazione.gatevista.modificaQui")}</a>}
        >
          <ChiApprova cfg={cfg} policy={policy} />
        </Blocco>
      </div>
    </section>
  );
}

function Blocco({ titolo, link, children }: { titolo: string; link: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3">
        <h4 className="m-0 text-[13px] font-semibold">{titolo}</h4>
        <span className="text-[12.5px]">{link}</span>
      </div>
      {children}
    </div>
  );
}

function Vuoto({ query }: { query: { isPending: boolean } }) {
  const t = useT();
  // Chi non ha il permesso su quella pagina non vede il blocco: resta il rimando.
  return (
    <p className="m-0 text-[12.5px] text-muted">
      {query.isPending ? t("configurazione.gatevista.carico") : t("configurazione.gatevista.nonVisibile")}
    </p>
  );
}

function RegoleDelGate({ policy, env }: { policy?: GatePolicy; env: string | null }) {
  const t = useT();
  if (!env) return <p className="m-0 text-[12.5px] text-muted">{t("configurazione.gatevista.nessunAmbiente")}</p>;
  if (!policy)
    return (
      <p className="m-0 text-[12.5px] text-muted">
        {t("configurazione.gatevista.senzaRegole", { env: envLabel(env) })}
      </p>
    );
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <p className="m-0 text-[13px]">
        <span className="font-semibold">{modeName(policy.mode)}</span>
        <span className="text-muted"> · {t("configurazione.gatevista.modoGate")}</span>
      </p>
      {policy.mode !== "off" && (
        <ul className="m-0 flex list-none flex-col p-0">
          {policy.rules.map((r, i) => (
            <li key={r.id || i} className="flex min-w-0 flex-col border-b border-hair py-1 text-[13px] last:border-b-0">
              <span className="font-semibold">{ruleName(r)}</span>
              <span className="text-muted [overflow-wrap:anywhere]">{ruleLine(r)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

const ORDINE: Mode[] = ["block", "warn"];

/** Per ogni classe di applicazione, quali controlli della pipeline bloccano e quali avvisano. */
function PipelinePerClasse({ state }: { state: PolicyState }) {
  const t = useT();
  const def = state.definition;
  const classi: PolicyClass[] = [...def.classes, def.fallback];
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      {!state.configured && (
        <p className="m-0 border-l-2 border-flag pl-2 text-[12.5px]">{t("configurazione.gatevista.proposta")}</p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {classi.map((c) => (
          <li key={c.key} className="flex min-w-0 flex-col border-b border-hair py-1 text-[13px] last:border-b-0">
            <span className="font-semibold">{c.name}</span>
            {ORDINE.map((m) => {
              const nomi = def.controls.filter((k) => c.modes[k.key] === m);
              return (
                <span key={m} className="[overflow-wrap:anywhere]">
                  <span className="text-muted">{MODE_NAME[m]}: </span>
                  {nomi.length === 0 ? (
                    <span className="text-muted">{t("configurazione.gatevista.nessuno")}</span>
                  ) : (
                    nomi.map((k, i) => (
                      <span key={k.key}>
                        {i > 0 && ", "}
                        {k.name}
                      </span>
                    ))
                  )}
                </span>
              );
            })}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** La soglia del gate sulle vulnerabilità e le scadenze con cui le CVE vanno chiuse. */
function SoglieVuln({ policy, gate }: { policy: VulnPolicy; gate?: GatePolicy }) {
  const t = useT();
  const regola = gate?.rules.find((r) => r.kind === "vulnerabilities");
  const giorni = (s: Sev): string => {
    const v = Object.values(policy.matrix[s] ?? {}).filter((x): x is number => typeof x === "number");
    if (v.length === 0) return t("configurazione.gatevista.nessunaScadenza");
    const a = Math.min(...v);
    const b = Math.max(...v);
    return a === b
      ? t("configurazione.gatevista.giorni", { count: a })
      : t("configurazione.gatevista.giorniDa", { a, b });
  };
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      {regola && (
        <p className="m-0 text-[13px]">
          <span className="font-semibold">{ruleName(regola)}</span>
          <span className="text-muted"> · {ruleLine(regola)}</span>
        </p>
      )}
      <p className="m-0 text-[12.5px] text-muted">
        {policy.default ? t("configurazione.gatevista.scadenzeDefault") : t("configurazione.gatevista.scadenze")}
      </p>
      <ul className="m-0 flex list-none flex-wrap gap-x-5 gap-y-0.5 p-0 text-[13px]">
        {SEVS.map((s) => (
          <li key={s}>
            <span className="text-muted">{t(`configurazione.gatevista.sev.${s}`)}: </span>
            {giorni(s)}
          </li>
        ))}
      </ul>
    </div>
  );
}

function ChiApprova({ cfg, policy }: { cfg: GateConfig; policy?: GatePolicy }) {
  const t = useT();
  const nomi = cfg.approvers.map((a) => a.name ?? a.role ?? a.member ?? "").filter(Boolean);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      {policy && !policy.override_enabled ? (
        <p className="m-0 text-[13px]">{t("configurazione.gatevista.overrideNo")}</p>
      ) : (
        <>
          <p className="m-0 text-[13px]">
            {nomi.length > 0
              ? t("configurazione.gatevista.approvano", { nomi: nomi.join(", ") })
              : t("configurazione.gatevista.nessunApprovatore")}
          </p>
          {policy && (
            <p className="m-0 text-[12.5px] text-muted">
              {t("configurazione.gatevista.durata", { count: policy.override_hours })}
            </p>
          )}
        </>
      )}
    </div>
  );
}
