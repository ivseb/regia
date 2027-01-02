import { developmentApps } from "./developmentApps";
import { useFilteredPages, usePages } from "../../components/Pages";
// DevSecOps, «Sviluppo» (/devsecops/development): una riga per ogni ramo o pull request attiva, con la
// pipeline e il confronto delle vulnerabilità con la destinazione (internal/modules/devsecops/devboard/development.go).
// L'altra vista sono gli aggiornamenti proposti dai robot e le immagini da ricostruire. Si seguono i rami,
// non le persone: l'autore non c'è.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import {
  panelsApi,
  type Attention,
  type Comparison,
  type Pipeline,
  type Ramo,
  type ServiceInDevelopment,
} from "../../api/panelsApi";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import { Apri, Azione, Mono, ServiceName, Panel, Scelta, Sezione, giorno, quando } from "./parts";
import { environmentName } from "../../components/environments";

export type DevelopmentSearch = { view?: "updates"; app?: string; who?: "people" | "bots"; attention?: boolean };

// i18n-ok: nomi di prodotti.
const PROVIDER: Record<string, string> = {
  github: "GitHub",
  gitlab: "GitLab",
  gitea: "Gitea",
  azure: "Azure DevOps",
  azure_devops: "Azure DevOps",
  jenkins: "Jenkins",
  bitbucket: "Bitbucket",
  circleci: "CircleCI",
};
export const nomeProvider = (p: string): string => PROVIDER[p] ?? (p === "other" ? "" : p);

/** Perché il ramo chiede qualcosa a qualcuno, a parole. */
export function warningText(a: Attention): string {
  switch (a.code) {
    case "new_vulns":
      return tr("panels.dev.att.new_vulns", { count: a.n });
    case "blocked":
      return [
        a.name ? tr("panels.dev.att.blocked_su", { stage: a.name }) : tr("panels.dev.att.blocked"),
        a.n > 0 ? tr("panels.dev.att.wouldClose", { count: a.n }) : "",
      ]
        .filter(Boolean)
        .join(". ");
    case "failed":
      return a.days > 0 ? tr("panels.dev.att.failed", { count: a.days }) : tr("panels.dev.att.failed_oggi");
    case "ready":
      return tr("panels.dev.att.ready", { count: a.days });
    case "hotfix":
      return tr("panels.dev.att.hotfix", { version: a.name });
    case "unmerged":
      return tr("panels.dev.att.unmerged", { version: a.name });
    case "review":
      return tr("panels.dev.att.review", { count: a.days });
    case "never_ran":
      return tr("panels.dev.att.never_ran");
    case "never_scanned":
      return tr("panels.dev.att.never_scanned");
  }
}

const TONO: Record<Pipeline["state"], string> = {
  none: "text-muted",
  queued: "text-accent",
  running: "font-semibold text-accent",
  passed: "text-ok",
  failed: "font-semibold text-danger",
};

export function pipelineText(p: Pipeline): string {
  switch (p.state) {
    case "passed":
      return tr("panels.dev.pip.passed");
    case "failed":
      return p.stage
        ? p.total > 1
          ? tr("panels.dev.pip.failed_stage", { stage: p.stage, step: p.step, total: p.total })
          : tr("panels.dev.pip.failed_su", { stage: p.stage })
        : tr("panels.dev.pip.failed");
    case "running":
      return p.total > 1 && p.step > 0
        ? tr("panels.dev.pip.running_stage", { step: p.step, total: p.total })
        : tr("panels.dev.pip.running");
    case "queued":
      return tr("panels.dev.pip.queued");
    default:
      return tr("panels.dev.pip.none");
  }
}

const ESITO: Record<string, () => string> = {
  passed: () => tr("panels.dev.fase.passed"),
  failed: () => tr("panels.dev.fase.failed"),
  running: () => tr("panels.dev.fase.running"),
  not_run: () => tr("panels.dev.fase.not_run"),
};
const TONO_FASE: Record<string, string> = { failed: "text-danger", running: "font-semibold", not_run: "text-muted" };

/** L'esito della pipeline; se arrivano le fasi, si aprono. */
export function PipelineOutcome({ p }: { p: Pipeline }) {
  const fasi = p.stages ?? [];
  if (fasi.length === 0) return <span className={TONO[p.state]}>{pipelineText(p)}</span>;
  return (
    <details>
      <summary className={`cursor-pointer ${TONO[p.state]}`}>{pipelineText(p)}</summary>
      <ul className="m-0 mt-1.5 flex list-none flex-col gap-0.5 p-0 text-[13.5px]">
        {fasi.map((f, i) => (
          <li key={`${f.name}${i}`} className={TONO_FASE[f.outcome] ?? ""}>
            {f.name}: {ESITO[f.outcome]?.() ?? f.outcome}
          </li>
        ))}
      </ul>
      {p.url && (
        <a href={p.url} target="_blank" rel="noreferrer" className="mt-1 inline-block text-[13.5px]">
          {tr("panels.dev.pip.open")}
        </a>
      )}
    </details>
  );
}

function respect(v: Comparison): string {
  switch (v.base) {
    case "branch":
      return tr("panels.dev.compared.ramo", { name: v.base_name });
    case "production":
      return tr("panels.dev.compared.produzione", { version: v.base_name });
    case "environment":
      return tr("panels.dev.compared.ambiente", { version: v.base_name });
    case "published":
      return tr("panels.dev.compared.pubblicata", { version: v.base_name });
    default:
      return "";
  }
}

/** Le vulnerabilità che il ramo porta o chiude rispetto alla sua destinazione. */
export function Difference({ v }: { v: Comparison }) {
  if (!v.analyzed) return <span className="text-muted">{tr("panels.dev.non_si_sa")}</span>;
  if (!v.base) {
    return (
      <>
        <span className={v.critical > 0 ? "text-danger" : ""}>
          {tr("panels.dev.no_comparison", { critical: v.critical, high: v.high })}
        </span>
        {v.version && (
          <span className="block text-[13px] text-muted">{tr("panels.dev.of_version", { version: v.version })}</span>
        )}
      </>
    );
  }
  return (
    <>
      {v.added + v.fixed === 0 ? (
        tr("panels.dev.no_difference")
      ) : (
        <>
          {v.added > 0 && (
            <span className="font-semibold text-danger">{tr("panels.dev.new_plural", { count: v.added })}</span>
          )}
          {v.added > 0 && v.fixed > 0 && ", "}
          {v.fixed > 0 && <span className="font-semibold text-ok">{tr("panels.dev.chiuse", { count: v.fixed })}</span>}
        </>
      )}
      <span className="block text-[13px] text-muted">{respect(v)}</span>
    </>
  );
}

/** Il pulsante della riga: l'azione, se si può avviare, o la pagina del ramo. */
export function DoOnBranch({ b }: { b: Ramo }) {
  const a = b.attention;
  if (!a) return null;
  if (a.action === "open")
    return b.url ? <Apri url={b.url} label={b.kind === "pull_request" ? tr("panels.dev.open_pr") : undefined} /> : null;
  return (
    <Azione
      r={{
        kind: a.action,
        service: b.service_id,
        branch: b.ref,
        update: a.action === "merge_update" ? a.update : undefined,
      }}
      url={b.url}
      urlLabel={b.kind === "pull_request" ? tr("panels.dev.open_pr") : undefined}
    />
  );
}

export function BranchName({ b }: { b: Ramo }) {
  return (
    <>
      {b.title && (
        <>
          <b className="block">{b.title}</b>
          <span className="block text-[13px] text-muted">
            {[
              b.number > 0 ? `#${b.number}` : "",
              b.state === "draft" ? tr("panels.dev.bozza") : "",
              b.origin === "bot" ? tr("panels.dev.automatica") : "",
            ]
              .filter(Boolean)
              .join(", ")}
          </span>
        </>
      )}
      {b.url ? (
        <a href={b.url} target="_blank" rel="noreferrer" className="nome">
          <Mono>{b.ref}</Mono>
        </a>
      ) : (
        <Mono>{b.ref}</Mono>
      )}
      {b.target && b.target !== b.ref && (
        <span className="text-[13px] text-muted"> {tr("panels.dev.verso", { target: b.target })}</span>
      )}
      {b.environment && (
        <span className="block text-[13px] text-muted">
          {tr("panels.dev.feeds", { env: environmentName(b.environment) })}
        </span>
      )}
      {b.attention && (
        <span className="block text-[13.5px] font-semibold text-flag" data-testid="attenzione">
          {warningText(b.attention)}
        </span>
      )}
    </>
  );
}

function Rami({ services }: { services: ServiceInDevelopment[] }) {
  return (
    <table className="tab-schede" data-testid="tabella-rami">
      <thead>
        <tr>
          <th scope="col" className="w-[34%]">
            {tr("panels.dev.col.ramo")}
          </th>
          <th scope="col">{tr("panels.dev.col.pipeline")}</th>
          <th scope="col">{tr("panels.dev.col.vulnerabilita")}</th>
          <th scope="col">{tr("panels.dev.col.pending")}</th>
          <th scope="col">{tr("panels.dev.col.ultimo")}</th>
          <th scope="col">
            <span className="sr-only">{tr("panels.col.azione")}</span>
          </th>
        </tr>
      </thead>
      {services.map((s) => (
        <tbody key={s.id}>
          <tr className="gruppo">
            <td colSpan={6}>
              <span className="flex flex-wrap items-baseline gap-x-3.5">
                <ServiceName name={s.name} app={s.application_ref} title={s.application} />
                <span className="text-[13px] text-muted">
                  {[
                    nomeProvider(s.provider),
                    s.application && s.application !== s.name ? s.application : "",
                    s.team ?? "",
                  ]
                    .filter(Boolean)
                    .join(", ")}
                </span>
              </span>
            </td>
          </tr>
          {s.branches.map((b) => (
            <tr key={b.id} data-testid={`ramo-${b.ref}`}>
              <td className="intera">
                <BranchName b={b} />
              </td>
              <td data-l={tr("panels.dev.col.pipeline")}>
                <div>
                  <PipelineOutcome p={b.pipeline} />
                </div>
              </td>
              <td data-l={tr("panels.vulnerabilita")}>
                <div>
                  <Difference v={b.vulns} />
                </div>
              </td>
              <td data-l={tr("panels.dev.col.pending")}>
                {b.updates > 0 ? <span className="tabular">{b.updates}</span> : <span className="text-muted">0</span>}
              </td>
              <td data-l={tr("panels.dev.col.ultimo")} className="whitespace-nowrap">
                {quando(b.last_at)}
              </td>
              <td className="fai">{b.attention ? <DoOnBranch b={b} /> : null}</td>
            </tr>
          ))}
        </tbody>
      ))}
    </table>
  );
}

const MOTORE: Record<string, () => string> = {
  renovate: () => "Renovate",
  dependabot: () => "Dependabot",
  other: () => tr("panels.dev.other_tool"),
};

const updatesOf = (app: string) => ({
  queryKey: ["pannelli", "aggiornamenti", app],
  queryFn: () => panelsApi.aggiornamenti({ application: app }),
});

function UpdatesView({ app }: { app: string }) {
  const q = useQuery({ ...updatesOf(app), placeholderData: keepPreviousData });
  const pager = useFilteredPages(
    q.data?.items ?? [],
    (u) => [u.service, u.application_ref, ...u.items.map((i) => i.title)],
    25,
    -1,
    app,
  );
  const d = q.data;
  if (!d) return q.error ? <ErrorNote error={q.error} /> : <Loading rows={4} />;
  return (
    <>
      <Sezione title={tr("panels.dev.upd.titolo")} note={tr("panels.dev.upd.nota")}>
        {pager.controls}
        {d.items.length === 0 ? (
          <p className="mt-4 mb-0 text-muted">{tr(app ? "panels.dev.upd.none_app" : "panels.dev.upd.vuoto")}</p>
        ) : (
          <table className="tab-schede" data-testid="tabella-aggiornamenti">
            <thead>
              <tr>
                <th scope="col" className="w-[40%]">
                  {tr("panels.col.applicazione")}
                </th>
                <th scope="col">{tr("panels.dev.upd.chi")}</th>
                <th scope="col">{tr("panels.dev.upd.importantOnes")}</th>
                <th scope="col">{tr("panels.dev.upd.small")}</th>
                <th scope="col">
                  <span className="sr-only">{tr("panels.col.azione")}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {pager.items.map((u) => (
                <tr key={u.service_id}>
                  <td className="intera">
                    <ServiceName name={u.service} app={u.application_ref} />
                    <details className="text-[13.5px]">
                      <summary className="cursor-pointer text-muted">
                        {[
                          u.open > 0 ? tr("panels.dev.upd.aperte", { count: u.open }) : "",
                          u.pending > 0 ? tr("panels.dev.upd.pending", { n: u.pending }) : "",
                        ]
                          .filter(Boolean)
                          .join(", ")}
                      </summary>
                      <ul className="m-0 mt-1.5 flex list-none flex-col gap-1.5 p-0">
                        {u.items.map((i) => (
                          <li key={i.id}>
                            {i.url ? (
                              <a href={i.url} target="_blank" rel="noreferrer">
                                {i.title || i.ref}
                              </a>
                            ) : (
                              i.title || i.ref
                            )}
                            <span className="text-muted">
                              {" "}
                              {(i.packages ?? [])
                                .slice(0, 3)
                                .map((p) => `${p.name} ${p.from} → ${p.to}`)
                                .join(", ")}
                              {(i.packages?.length ?? 0) > 3 &&
                                ` ${tr("panels.and_others", { count: i.packages!.length - 3 })}`}
                              {i.state === "pending_approval"
                                ? `. ${tr("panels.dev.upd.in_coda")}`
                                : i.days > 0
                                  ? `. ${tr("panels.dev.upd.aperta", { count: i.days })}`
                                  : ""}
                            </span>
                          </li>
                        ))}
                      </ul>
                    </details>
                  </td>
                  <td data-l={tr("panels.dev.upd.chi")}>
                    {u.engines.map((e) => MOTORE[e]?.() ?? e).join(", ") || (
                      <span className="text-muted">{tr("panels.dev.upd.nessuno")}</span>
                    )}
                  </td>
                  <td data-l={tr("panels.dev.upd.importantOnes")} className="tabular">
                    {u.major}
                  </td>
                  <td data-l={tr("panels.dev.upd.small")} className="tabular">
                    {u.minor}
                  </td>
                  <td className="fai">
                    <Azione
                      r={{ kind: "renovate", service: u.service_id }}
                      label={tr("vulnerabilities.rnv.azione.cerca")}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Sezione>
      <Sezione title={tr("panels.dev.img.titolo")} note={tr("panels.dev.img.nota")}>
        {d.images.length === 0 ? (
          <p className="mt-4 mb-0 text-muted">{tr(app ? "panels.dev.img.none_app" : "panels.dev.img.vuoto")}</p>
        ) : (
          <table className="tab-schede" data-testid="tabella-immagini">
            <thead>
              <tr>
                <th scope="col" className="w-[40%]">
                  {tr("panels.col.applicazione")}
                </th>
                <th scope="col">{tr("panels.dev.img.built")}</th>
                <th scope="col">{tr("panels.dev.img.chiude")}</th>
                <th scope="col">
                  <span className="sr-only">{tr("panels.col.azione")}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {d.images.map((i) => (
                <tr key={i.service_id}>
                  <td className="intera">
                    <ServiceName name={i.service} app={i.application_ref} /> <Mono>{i.version}</Mono>
                  </td>
                  <td data-l={tr("panels.dev.img.built")}>
                    {tr("panels.dev.img.quando", { day: giorno(i.built_at), count: i.days })}
                  </td>
                  <td data-l={tr("panels.dev.img.chiude")}>
                    <b className="tabular">{i.closes}</b>
                  </td>
                  <td className="fai">
                    <Azione r={{ kind: "rebuild_image", service: i.service_id }} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Sezione>
    </>
  );
}

/** Solo rami duraturi, con la pipeline superata e niente da chiedere: non c'è lavoro in corso. */
const fermo = (s: ServiceInDevelopment) =>
  s.branches.every(
    (b) =>
      b.lasting &&
      b.kind === "branch" &&
      !b.attention &&
      b.pipeline.state === "passed" &&
      b.vulns.analyzed &&
      b.vulns.added + b.vulns.fixed === 0,
  );

export function SviluppoPage({
  search,
  onSearch,
}: {
  search: DevelopmentSearch;
  onSearch: (s: DevelopmentSearch) => void;
}) {
  const [regole, setRules] = useState(false);
  const [show, setShow] = useState(false);
  const app = search.app ?? "";
  const vista = search.view ?? "branches";
  // L'elenco intero serve anche alla scelta dell'applicazione: il filtro si fa qui, senza richiamare il server.
  const q = useQuery({ queryKey: ["pannelli", "sviluppo"], queryFn: () => panelsApi.sviluppo() });
  const d = q.data;
  // Gli aggiornamenti di tutte: chi non ha rami aperti si deve poter scegliere lo stesso.
  const updates = useQuery({ ...updatesOf(""), enabled: vista === "updates" }).data;
  const apps = developmentApps(d?.services ?? [], [...(updates?.items ?? []), ...(updates?.images ?? [])]);
  const services = (d?.services ?? [])
    .filter((s) => !app || s.application_ref === app)
    .map((s) => ({
      ...s,
      branches: s.branches.filter(
        (b) =>
          (!search.who || (search.who === "bots") === (b.origin === "bot")) && (!search.attention || !!b.attention),
      ),
    }))
    .filter((s) => s.branches.length > 0);
  const filtrato = !!(app || search.who || search.attention);
  // Chi non ha lavoro in corso sta dietro un pulsante, ma solo se resta qualcosa da vedere.
  const stalled = filtrato ? [] : services.filter(fermo);
  const raccolti = stalled.length > 1 && stalled.length < services.length;
  const page = usePages(
    raccolti && !show ? services.filter((s) => !stalled.includes(s)) : services,
    JSON.stringify([search, show]),
  );
  return (
    <Panel aiuto={tr("panels.dev.intro")} title={tr("panels.sviluppo")} testid="pannello-sviluppo">
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-end gap-x-5 gap-y-3">
          <Scelta
            label={tr("panels.vista")}
            value={vista}
            onChange={(v) => onSearch({ ...search, view: v === "updates" ? v : undefined })}
            testid="sviluppo-vista"
            options={[
              { key: "branches", label: tr("panels.dev.vista.rami") },
              { key: "updates", label: tr("panels.dev.vista.aggiornamenti") },
            ]}
          />
          {(apps.length > 1 || app) && (
            <label className="flex min-w-0 flex-col gap-1 text-[13px] text-muted">
              {tr("panels.col.applicazione")}
              <Select
                className="field py-1.5 text-fg"
                value={app}
                onChange={(e) => onSearch({ ...search, app: e.target.value || undefined })}
              >
                <option value="">{tr("governance.vulnerabilities.all_applications")}</option>
                {app && !apps.some(([k]) => k === app) && <option value={app}>{app}</option>}
                {apps.map(([k, n]) => (
                  <option key={k} value={k}>
                    {n}
                  </option>
                ))}
              </Select>
            </label>
          )}
          {vista === "branches" && (
            <>
              <label className="flex min-w-0 flex-col gap-1 text-[13px] text-muted">
                {tr("panels.dev.chi")}
                <Select
                  className="field py-1.5 text-fg"
                  value={search.who ?? ""}
                  onChange={(e) =>
                    onSearch({ ...search, who: (e.target.value || undefined) as DevelopmentSearch["who"] })
                  }
                >
                  <option value="">{tr("panels.dev.chi.tutti")}</option>
                  <option value="people">{tr("panels.dev.chi.persone")}</option>
                  <option value="bots">{tr("panels.dev.chi.robot")}</option>
                </Select>
              </label>
              <label className="flex items-center gap-2 pb-1.5 text-[13.5px]">
                <input
                  type="checkbox"
                  checked={!!search.attention}
                  onChange={(e) => onSearch({ ...search, attention: e.target.checked || undefined })}
                />
                {tr("panels.dev.only_attention")}
              </label>
            </>
          )}
        </div>
      </div>
      {vista === "updates" ? (
        <UpdatesView app={app} />
      ) : (
        <div className="flex min-w-0 flex-col gap-3">
          <ErrorNote error={q.error} />
          {q.isPending && <Loading rows={6} />}
          {d && services.length === 0 && (
            <p className="m-0 max-w-[70ch] text-muted" data-testid="sviluppo-vuoto">
              {filtrato ? (
                tr("panels.dev.empty_filters")
              ) : (
                <>
                  {tr("panels.dev.vuoto")} <Link to="/settings/links">{tr("panels.how_to_connect")}</Link>
                </>
              )}
            </p>
          )}
          {page.controls}
          {services.length > 0 && <Rami services={page.items} />}
          {raccolti && (
            <p className="m-0">
              <button
                type="button"
                className="cursor-pointer border-0 bg-transparent p-0 text-left text-accent underline"
                onClick={() => setShow((v) => !v)}
                data-testid="mostra-fermi"
              >
                {show ? tr("panels.dev.hide") : tr("panels.dev.show", { count: stalled.length })}
              </button>
            </p>
          )}
          {d && (
            <div className="flex flex-col gap-1.5 text-[13.5px] text-muted">
              {d.closed + d.stale > 0 && (
                <p className="m-0" data-testid="rami-fuori">
                  {tr("panels.dev.outside", { closed: d.closed, stale: d.stale, days: d.days })}{" "}
                  <button
                    type="button"
                    className="cursor-pointer border-0 bg-transparent p-0 text-accent underline"
                    onClick={() => setRules(true)}
                  >
                    {tr("panels.dev.regole")}
                  </button>
                </p>
              )}
              {d.silent.length > 0 && !filtrato && (
                <p className="m-0">
                  {tr("panels.dev.mutes", { count: d.silent.length })}{" "}
                  {d.silent
                    .slice(0, 12)
                    .map((a) => a.title || a.ref)
                    .join(", ")}
                  {d.silent.length > 12 && ` ${tr("panels.and_others", { count: d.silent.length - 12 })}`}.{" "}
                  <Link to="/settings/links">{tr("panels.how_to_connect")}</Link>
                </p>
              )}
            </div>
          )}
        </div>
      )}
      {regole && d && (
        <Dialog title={tr("panels.dev.regole")} onClose={() => setRules(false)} wide>
          <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5 text-[14px]">
            <li>{tr("panels.dev.regole.1")}</li>
            <li>{tr("panels.dev.regole.2")}</li>
            <li>{tr("panels.dev.regole.3", { days: d.days })}</li>
          </ul>
          <p className="m-0 text-[14px]">
            <Link to="/settings/devsecops">{tr("panels.dev.regole.dove")}</Link>
          </p>
        </Dialog>
      )}
    </Panel>
  );
}
