// Accanto alle regole del gate, il resto di ciò che decide un rilascio: i controlli che la pipeline deve fare per classe
// di applicazione, le scadenze delle vulnerabilità e chi approva gli override. Sola lettura: ogni blocco rimanda alla
// pagina in cui si modifica.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { polApi, MODE_NAME, type Mode, type PolicyClass, type PolicyState } from "../../api/policyApi";
import { vulnApi, type Policy as VulnPolicy, type Sev } from "../../api/vulnApi";
import type { GateConfig, GatePolicy } from "../../api/gateApi";
import { useT } from "../../i18n/react";

const SEVS: Sev[] = ["critical", "high", "medium", "low"];

/** Ciò che conta oltre alle regole: si legge qui e si cambia nella sua pagina. */
export function GateOverview({ cfg, env }: { cfg: GateConfig; env: string | null }) {
  const t = useT();
  const pipeline = useQuery({ queryKey: ["pol-policy"], queryFn: polApi.policy, retry: false });
  const vuln = useQuery({ queryKey: ["vuln-config"], queryFn: vulnApi.config, retry: false });
  const policy = env ? cfg.policies.find((p) => p.environment === env) : undefined;
  return (
    <div className="grid min-w-0 grid-cols-1 gap-x-8 gap-y-6 lg:grid-cols-3">
      <Block
        titolo={t("settings.gatevista.pipeline")}
        link={
          <Link to="/settings/devsecops/policy">
            {t(cfg.can_edit ? "settings.gatevista.editPipeline" : "settings.gatevista.open")}
          </Link>
        }
      >
        {pipeline.data ? <PipelineByClass state={pipeline.data} /> : <Vuoto query={pipeline} />}
      </Block>
      <Block
        titolo={t("settings.gatevista.vulnerabilita")}
        link={
          <Link to="/settings/vulnerabilities">
            {t(cfg.can_edit ? "settings.gatevista.editVuln" : "settings.gatevista.open")}
          </Link>
        }
      >
        {vuln.data ? <VulnThresholds policy={vuln.data.policy} /> : <Vuoto query={vuln} />}
      </Block>
      <Block
        titolo={t("settings.gatevista.approva")}
        link={
          <a href="#gate-approvatori">{t(cfg.can_edit ? "settings.gatevista.change" : "settings.gatevista.open")}</a>
        }
      >
        <WhoApproves cfg={cfg} policy={policy} />
      </Block>
    </div>
  );
}

function Block({ titolo, link, children }: { titolo: string; link: React.ReactNode; children: React.ReactNode }) {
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
      {query.isPending ? t("settings.gatevista.carico") : t("settings.gatevista.notVisible")}
    </p>
  );
}

const ORDINE: Mode[] = ["block", "warn"];

/** Per ogni classe di applicazione, quali controlli della pipeline bloccano e quali avvisano. */
function PipelineByClass({ state }: { state: PolicyState }) {
  const t = useT();
  const def = state.definition;
  const classi: PolicyClass[] = [...def.classes, def.fallback];
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      {!state.configured && (
        <p className="m-0 border-l-2 border-flag pl-2 text-[12.5px]">{t("settings.gatevista.proposta")}</p>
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
                    <span className="text-muted">{t("settings.gatevista.nessuno")}</span>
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

/** Le scadenze con cui le CVE vanno chiuse. */
function VulnThresholds({ policy }: { policy: VulnPolicy }) {
  const t = useT();
  const giorni = (s: Sev): string => {
    const v = Object.values(policy.matrix[s] ?? {}).filter((x): x is number => typeof x === "number");
    if (v.length === 0) return t("settings.gatevista.noDeadline");
    const a = Math.min(...v);
    const b = Math.max(...v);
    return a === b ? t("settings.gatevista.giorni", { count: a }) : t("settings.gatevista.daysFrom", { a, b });
  };
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <p className="m-0 text-[12.5px] text-muted">
        {policy.default ? t("settings.gatevista.defaultDeadlines") : t("settings.gatevista.scadenze")}
      </p>
      <ul className="m-0 flex list-none flex-wrap gap-x-5 gap-y-0.5 p-0 text-[13px]">
        {SEVS.map((s) => (
          <li key={s}>
            <span className="text-muted">{t(`settings.gatevista.sev.${s}`)}: </span>
            {giorni(s)}
          </li>
        ))}
      </ul>
    </div>
  );
}

function WhoApproves({ cfg, policy }: { cfg: GateConfig; policy?: GatePolicy }) {
  const t = useT();
  const nomi = cfg.approvers.map((a) => a.name ?? a.role ?? a.member ?? "").filter(Boolean);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      {policy && !policy.override_enabled ? (
        <p className="m-0 text-[13px]">{t("settings.gatevista.overrideNo")}</p>
      ) : (
        <>
          <p className="m-0 text-[13px]">
            {nomi.length > 0
              ? t("settings.gatevista.approve_pl", { nomi: nomi.join(", ") })
              : t("settings.gatevista.noApprover")}
          </p>
          {policy && (
            <p className="m-0 text-[12.5px] text-muted">
              {t("settings.gatevista.durata", { count: policy.override_hours })}
            </p>
          )}
        </>
      )}
    </div>
  );
}
