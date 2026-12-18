// Renovate nel dettaglio di un'applicazione (DevSecOps, passo 5; internal/modules/devsecops/renovate.go):
// per ogni servizio gli aggiornamenti delle dipendenze in attesa (in rosso quelli che toccano un
// pacchetto bloccato da una correzione o che introducono un override), il confronto tra la
// configurazione del repository e quella che Regia genera dalla politica, e la proposta della
// configurazione con una pull request (mai sul ramo principale) o il file da copiare.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../select";
import { tr } from "../../i18n/core";
import { ApiError } from "../../api";
import { ErrorNote, SectionTitle, ago } from "../../ui";
import { CRIT_NAME, type Crit } from "../../vulnApi";
import { campaignApi, type DependencyUpdate, type RenovateServiceView } from "../../vulnCampaignApi";
import { daGuardare, jsonLeggibile, ordinaAggiornamenti } from "../../vulnCampaign";
import { UNIONE } from "./RenovatePolicyEditor";
import { CercaAggiornamenti, ChiediProposta } from "./RenovateActions";

const CONFRONTO: Record<string, string> = {
  get unknown() {
    return tr("vulnerabilities.rnv.confronto.unknown");
  },
  get missing() {
    return tr("vulnerabilities.rnv.confronto.missing");
  },
  get aligned() {
    return tr("vulnerabilities.rnv.confronto.aligned");
  },
  get different() {
    return tr("vulnerabilities.rnv.confronto.different");
  },
  get invalid() {
    return tr("vulnerabilities.rnv.confronto.invalid");
  },
};
/** Il servizio su cui si apre la pull request di Renovate. */
const VIA_NAME: Record<string, string> = {
  github: "GitHub", // i18n-ok: nome del prodotto
  gitea: "Gitea", // i18n-ok: nome del prodotto
};
const CONFRONTO_MARK: Record<string, string> = {
  unknown: "border-hair",
  missing: "border-flag",
  aligned: "border-ok",
  different: "border-flag",
  invalid: "border-danger",
};

/** La sezione «Renovate» per i servizi di un'applicazione. */
export function RenovateSection({ services }: { services: { id: string; name: string; on_pipeline: boolean }[] }) {
  const list = services.filter((s) => s.on_pipeline);
  const [sel, setSel] = useState(list[0]?.id ?? "");
  if (list.length === 0) return null;
  const title = tr("vulnerabilities.rnv.servizio.titolo");
  return (
    <section className="flex min-w-0 flex-col gap-3" aria-label={title} data-testid="renovate-servizio">
      <SectionTitle
        aside={
          list.length > 1 ? (
            <Select
              className="field py-1 text-[12.5px]"
              aria-label={tr("governance.devsecops.servizio")}
              value={sel}
              onChange={(e) => setSel(e.target.value)}
            >
              {list.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </Select>
          ) : undefined
        }
      >
        {title}
      </SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">
        {tr("vulnerabilities.rnv.servizio.spiega")}{" "}
        <Link to="/devsecops/development" search={{ vista: "aggiornamenti" }}>
          {tr("vulnerabilities.rnv.tutti")}
        </Link>
      </p>
      {sel && <ServiceRenovate id={sel} />}
    </section>
  );
}

function ServiceRenovate({ id }: { id: string }) {
  const q = useQuery({ queryKey: ["vuln-renovate", id], queryFn: () => campaignApi.renovateService(id) });
  const v = q.data;
  // Chi non vede DevSecOps non vede nemmeno questa parte: niente errore, niente sezione.
  if (q.error instanceof ApiError && q.error.status === 403) return null;
  if (!v) return <ErrorNote error={q.error} />;
  return (
    <div className="flex min-w-0 flex-col gap-4">
      <Aggiornamenti v={v} />
      <Configurazione v={v} />
    </div>
  );
}

/** Un aggiornamento in attesa. */
function Aggiornamento({ u }: { u: DependencyUpdate }) {
  const red = u.risk !== "ok";
  const inAttesa = u.state === "pending_approval";
  return (
    <li
      className={`border-b border-hair py-2 pl-3 ${red ? "border-l-4 border-l-danger" : "border-l-4 border-l-transparent"}`}
      data-testid="aggiornamento"
      data-rischio={u.risk}
      data-stato={u.state}
    >
      <span className="flex flex-wrap items-baseline gap-x-2">
        {u.url ? (
          <a href={u.url} target="_blank" rel="noreferrer" className="font-semibold">
            {u.title}
          </a>
        ) : (
          <span className="font-semibold">{u.title}</span>
        )}
        <span className="text-[12px] font-semibold" data-testid="aggiornamento-stato">
          {tr(inAttesa ? "vulnerabilities.agg.stato.da_approvare" : "vulnerabilities.agg.stato.aperta")}
        </span>
        <span className="text-[12px] text-muted">
          {tr(`vulnerabilities.rnv.tipo.${u.update_type}` as "vulnerabilities.rnv.tipo.other")}
        </span>
        {u.automerge && <span className="text-[12px] text-muted">· {tr("vulnerabilities.rnv.si_unisce_da_se")}</span>}
        <span className="ml-auto text-[12px] text-muted tabular">
          {tr("vulnerabilities.rnv.aperto_da", { count: u.days })}
        </span>
      </span>
      {u.risk === "locked" && (
        <span className="mt-0.5 block text-[12.5px] font-semibold text-danger">
          {tr("vulnerabilities.rnv.rischio.locked", {
            pkg: [...new Set(u.locked.map((l) => l.package))].join(", "),
            fix: [...new Set(u.locked.map((l) => l.fix))].join(", "),
          })}
        </span>
      )}
      {u.override && (
        <span className="mt-0.5 block text-[12.5px] font-semibold text-danger">
          {tr("vulnerabilities.rnv.rischio.override")}
        </span>
      )}
      {u.packages.length > 0 && (
        <span className="mt-0.5 block font-mono text-[12px] text-muted">
          {u.packages.map((p) => `${p.name}${p.from || p.to ? ` ${p.from ?? "?"} → ${p.to ?? "?"}` : ""}`).join(" · ")}
        </span>
      )}
      {inAttesa && (
        <span className="mt-1 block">
          <ChiediProposta aggiornamento={{ id: u.id, state: u.state, service: u.service_id }} />
        </span>
      )}
    </li>
  );
}

function Aggiornamenti({ v }: { v: RenovateServiceView }) {
  const xs = ordinaAggiornamenti(v.updates);
  const red = daGuardare(xs);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span className="flex flex-wrap items-baseline gap-x-3">
        <span className="label text-muted">{tr("vulnerabilities.rnv.in_attesa")}</span>
        <span className="text-[12.5px] tabular">{tr("vulnerabilities.rnv.n_aggiornamenti", { count: xs.length })}</span>
        {red > 0 && (
          <span className="text-[12.5px] font-semibold text-danger">
            {tr("vulnerabilities.rnv.da_guardare", { count: red })}
          </span>
        )}
      </span>
      {xs.length === 0 ? (
        <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.rnv.nessun_aggiornamento")}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col border-t border-hair p-0">
          {xs.map((u) => (
            <Aggiornamento key={u.id} u={u} />
          ))}
        </ul>
      )}
      {xs.some((u) => u.state === "pending_approval") && (
        <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.agg.stato.spiega")}</p>
      )}
      <CercaAggiornamenti servizio={v.service_id} />
    </div>
  );
}

function Configurazione({ v }: { v: RenovateServiceView }) {
  const qc = useQueryClient();
  const [copied, setCopied] = useState(false);
  const done = (r: RenovateServiceView) => qc.setQueryData(["vuln-renovate", v.service_id], r);
  const read = useMutation({ mutationFn: () => campaignApi.readRenovate(v.service_id), onSuccess: done });
  const propose = useMutation({ mutationFn: () => campaignApi.proposeRenovate(v.service_id), onSuccess: done });
  const cmp = v.comparison;
  const last = v.proposals[0];
  // Una proposta ancora aperta non se ne apre un'altra; mai letto: prima si legge il file.
  const openProposal = !!last && !last.closed_at;
  const canPropose =
    !!v.pull_request_repository &&
    v.can_propose &&
    (cmp.status === "different" || cmp.status === "missing" || cmp.status === "invalid") &&
    !openProposal;
  const proposalState = !last ? "" : !last.closed_at ? "aperta" : cmp.status === "aligned" ? "unita" : "chiusa";
  const crit = CRIT_NAME[v.criticality as Crit] ?? v.criticality;
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(v.content);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  };
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <span className="label text-muted">{tr("vulnerabilities.rnv.configurazione")}</span>
      <p className="m-0 text-[13px]">
        {tr("vulnerabilities.rnv.regola", {
          criticita: crit,
          count: v.class.min_release_age_days,
          unione: (UNIONE[v.class.automerge] ?? v.class.automerge).toLowerCase(),
        })}
        {v.locks.length > 0 && (
          <span className="block">
            {tr("vulnerabilities.rnv.bloccati", { pkg: [...new Set(v.locks.map((l) => l.package))].join(", ") })}
          </span>
        )}
      </p>
      <p
        className={`m-0 border-l-2 pl-3 text-[12.5px] ${CONFRONTO_MARK[cmp.status] ?? "border-hair"}`}
        data-testid="confronto"
        data-stato={cmp.status}
      >
        <span className="font-semibold">{CONFRONTO[cmp.status] ?? cmp.status}</span>
        {v.current && (
          <span className="text-muted">
            {" · "}
            {tr(v.current.source === "ci" ? "vulnerabilities.rnv.letto_ci" : "vulnerabilities.rnv.letto_connettore", {
              path: v.current.path,
              when: ago(v.current.read_at),
            })}
          </span>
        )}
        {!v.current && v.missing_read_at && (
          <span className="text-muted">
            {" · "}
            {tr("vulnerabilities.rnv.letto_senza_file", { when: ago(v.missing_read_at) })}
          </span>
        )}
        {v.dependabot && cmp.status !== "aligned" && cmp.status !== "different" && (
          <span className="block" data-testid="usa-dependabot">
            {tr("vulnerabilities.rnv.usa_dependabot")}
          </span>
        )}
        {cmp.missing_locks.length > 0 && (
          <span className="block text-danger">
            {tr("vulnerabilities.rnv.mancano_blocchi", { pkg: cmp.missing_locks.join(", ") })}
          </span>
        )}
        {cmp.overrides_allowed && (
          <span className="block text-danger">{tr("vulnerabilities.rnv.override_permessi")}</span>
        )}
        {cmp.status === "different" && cmp.differences.length > 0 && (
          <span className="block" data-testid="renovate-diverso">
            {tr("vulnerabilities.rnv.diverso_in", { keys: cmp.differences.map((d) => d.key).join(", ") })}
          </span>
        )}
        {cmp.status === "unknown" && v.pull_request_repository && (
          <span className="block text-muted">{tr("vulnerabilities.rnv.mai_letto")}</span>
        )}
      </p>
      {last && (
        <p className="m-0 text-[12.5px]">
          {tr("vulnerabilities.rnv.proposta", { who: last.by ?? "—", when: ago(last.at) })}{" "}
          {last.url ? (
            <a href={last.url} target="_blank" rel="noreferrer">
              {last.number ? `#${last.number}` : last.branch}
            </a>
          ) : (
            <span className="font-mono">{last.branch}</span>
          )}
          {" · "}
          <span data-testid="proposta-stato" data-stato={proposalState}>
            {tr(`vulnerabilities.rnv.proposta_${proposalState}` as "vulnerabilities.rnv.proposta_aperta")}
          </span>
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {canPropose && (
          <button
            type="button"
            className="btn btn-primary"
            disabled={propose.isPending}
            onClick={() => propose.mutate()}
          >
            {tr("vulnerabilities.rnv.proponi")}
          </button>
        )}
        {v.pull_request_repository && v.can_propose && (
          <button
            type="button"
            className={`btn${cmp.status === "unknown" ? " btn-primary" : ""}`}
            disabled={read.isPending}
            onClick={() => read.mutate()}
          >
            {tr(cmp.status === "unknown" ? "vulnerabilities.rnv.leggi" : "vulnerabilities.rnv.rileggi")}
          </button>
        )}
        {!v.pull_request_repository && (
          <span className="text-[12.5px] text-muted">{tr("vulnerabilities.rnv.copia_spiega", { path: v.path })}</span>
        )}
        {v.pull_request_repository && v.can_propose && v.pull_request_via && (
          <span className="text-[12.5px] text-muted" data-testid="renovate-via">
            {tr("gitea.operazioni.rnv.via", { via: VIA_NAME[v.pull_request_via] ?? v.pull_request_via })}
          </span>
        )}
        <button type="button" className="btn" onClick={() => void copy()}>
          {tr("vulnerabilities.rnv.copia")}
        </button>
        {copied && (
          <span className="text-[12.5px] text-ok" role="status">
            {tr("vulnerabilities.rnv.copiato")}
          </span>
        )}
      </div>
      <ErrorNote error={propose.error ?? read.error} />
      <details className="border-t border-hair pt-2" data-testid="renovate-tecnici">
        <summary className="cursor-pointer text-[12.5px] font-semibold text-muted">
          {tr("vulnerabilities.fx.tecnici.titolo")}
        </summary>
        <div className="mt-2 grid grid-cols-1 gap-3 lg:grid-cols-2">
          <div className="flex min-w-0 flex-col gap-1">
            <span className="text-[12px] text-muted">{tr("vulnerabilities.rnv.generata", { path: v.path })}</span>
            <pre
              className="m-0 max-h-96 overflow-auto border border-hair bg-sel/40 p-3 font-mono text-[12px]"
              data-testid="renovate-generato"
            >
              {v.content}
            </pre>
          </div>
          {v.current && (
            <div className="flex min-w-0 flex-col gap-1">
              <span className="text-[12px] text-muted">
                {tr("vulnerabilities.rnv.attuale", { path: v.current.path })}
              </span>
              <pre className="m-0 max-h-96 overflow-auto border border-hair p-3 font-mono text-[12px]">
                {jsonLeggibile(v.current.content)}
              </pre>
            </div>
          )}
        </div>
        {cmp.differences.length > 0 && (
          <table className="mt-3 w-full border-collapse text-[12px]">
            <thead>
              <tr className="label text-left text-muted">
                <th scope="col" className="border-b border-rule pr-2">
                  {tr("vulnerabilities.rnv.diff.chiave")}
                </th>
                <th scope="col" className="border-b border-rule px-2">
                  {tr("vulnerabilities.rnv.diff.atteso")}
                </th>
                <th scope="col" className="border-b border-rule pl-2">
                  {tr("vulnerabilities.rnv.diff.attuale")}
                </th>
              </tr>
            </thead>
            <tbody>
              {cmp.differences.map((d) => (
                <tr key={d.key} className="border-b border-hair align-top font-mono">
                  <td className="py-1 pr-2">{d.key}</td>
                  <td className="px-2 py-1 break-all">{d.expected}</td>
                  <td className="py-1 pl-2 break-all">{d.current}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <p className="mt-2 mb-0 text-[12px] text-muted">{tr("vulnerabilities.rnv.ci_spiega")}</p>
      </details>
    </div>
  );
}
