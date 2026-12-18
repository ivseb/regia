import { useFilteredPages, usePages } from "../../components/Pages";
// DevSecOps, «Sviluppo» (/devsecops/sviluppo): una riga per ogni ramo o pull request attiva, con la
// pipeline e il confronto delle vulnerabilità con la destinazione (internal/modules/devsecops/development.go).
// L'altra vista sono gli aggiornamenti proposti dai robot e le immagini da ricostruire. Si seguono i rami,
// non le persone: l'autore non c'è.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import {
  pannelliApi,
  type Attenzione,
  type Confronto,
  type Pipeline,
  type Ramo,
  type ServizioInSviluppo,
} from "../../panelsApi";
import { Select } from "../../select";
import { ErrorNote, Loading } from "../../ui";
import { Dialog } from "../work-ui";
import { Apri, Azione, Mono, NomeServizio, Pannello, Scelta, Sezione, giorno, quando } from "./parts";
import { nomeAmbiente } from "../../environments";

export type SviluppoSearch = { vista?: "aggiornamenti"; app?: string; chi?: "persone" | "robot"; attenzione?: boolean };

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
export function testoAttenzione(a: Attenzione): string {
  switch (a.code) {
    case "new_vulns":
      return tr("pannelli.svi.att.new_vulns", { count: a.n });
    case "blocked":
      return [
        a.name ? tr("pannelli.svi.att.blocked_su", { stage: a.name }) : tr("pannelli.svi.att.blocked"),
        a.n > 0 ? tr("pannelli.svi.att.chiuderebbe", { count: a.n }) : "",
      ]
        .filter(Boolean)
        .join(". ");
    case "failed":
      return a.days > 0 ? tr("pannelli.svi.att.failed", { count: a.days }) : tr("pannelli.svi.att.failed_oggi");
    case "ready":
      return tr("pannelli.svi.att.ready", { count: a.days });
    case "hotfix":
      return tr("pannelli.svi.att.hotfix", { version: a.name });
    case "unmerged":
      return tr("pannelli.svi.att.unmerged", { version: a.name });
    case "review":
      return tr("pannelli.svi.att.review", { count: a.days });
    case "never_ran":
      return tr("pannelli.svi.att.never_ran");
    case "never_scanned":
      return tr("pannelli.svi.att.never_scanned");
  }
}

const TONO: Record<Pipeline["state"], string> = {
  none: "text-muted",
  queued: "text-accent",
  running: "font-semibold text-accent",
  passed: "text-ok",
  failed: "font-semibold text-danger",
};

export function testoPipeline(p: Pipeline): string {
  switch (p.state) {
    case "passed":
      return tr("pannelli.svi.pip.passed");
    case "failed":
      return p.stage
        ? p.total > 1
          ? tr("pannelli.svi.pip.failed_fase", { stage: p.stage, step: p.step, total: p.total })
          : tr("pannelli.svi.pip.failed_su", { stage: p.stage })
        : tr("pannelli.svi.pip.failed");
    case "running":
      return p.total > 1 && p.step > 0
        ? tr("pannelli.svi.pip.running_fase", { step: p.step, total: p.total })
        : tr("pannelli.svi.pip.running");
    case "queued":
      return tr("pannelli.svi.pip.queued");
    default:
      return tr("pannelli.svi.pip.none");
  }
}

const ESITO: Record<string, () => string> = {
  passed: () => tr("pannelli.svi.fase.passed"),
  failed: () => tr("pannelli.svi.fase.failed"),
  running: () => tr("pannelli.svi.fase.running"),
  not_run: () => tr("pannelli.svi.fase.not_run"),
};
const TONO_FASE: Record<string, string> = { failed: "text-danger", running: "font-semibold", not_run: "text-muted" };

/** L'esito della pipeline; se arrivano le fasi, si aprono. */
export function EsitoPipeline({ p }: { p: Pipeline }) {
  const fasi = p.stages ?? [];
  if (fasi.length === 0) return <span className={TONO[p.state]}>{testoPipeline(p)}</span>;
  return (
    <details>
      <summary className={`cursor-pointer ${TONO[p.state]}`}>{testoPipeline(p)}</summary>
      <ul className="m-0 mt-1.5 flex list-none flex-col gap-0.5 p-0 text-[13.5px]">
        {fasi.map((f, i) => (
          <li key={`${f.name}${i}`} className={TONO_FASE[f.outcome] ?? ""}>
            {f.name}: {ESITO[f.outcome]?.() ?? f.outcome}
          </li>
        ))}
      </ul>
      {p.url && (
        <a href={p.url} target="_blank" rel="noreferrer" className="mt-1 inline-block text-[13.5px]">
          {tr("pannelli.svi.pip.apri")}
        </a>
      )}
    </details>
  );
}

function rispetto(v: Confronto): string {
  switch (v.base) {
    case "branch":
      return tr("pannelli.svi.rispetto.ramo", { name: v.base_name });
    case "production":
      return tr("pannelli.svi.rispetto.produzione", { version: v.base_name });
    case "environment":
      return tr("pannelli.svi.rispetto.ambiente", { version: v.base_name });
    case "published":
      return tr("pannelli.svi.rispetto.pubblicata", { version: v.base_name });
    default:
      return "";
  }
}

/** Le vulnerabilità che il ramo porta o chiude rispetto alla sua destinazione. */
export function Differenza({ v }: { v: Confronto }) {
  if (!v.analyzed) return <span className="text-muted">{tr("pannelli.svi.non_si_sa")}</span>;
  if (!v.base) {
    return (
      <>
        <span className={v.critical > 0 ? "text-danger" : ""}>
          {tr("pannelli.svi.senza_confronto", { critical: v.critical, high: v.high })}
        </span>
        {v.version && (
          <span className="block text-[13px] text-muted">
            {tr("pannelli.svi.della_versione", { version: v.version })}
          </span>
        )}
      </>
    );
  }
  return (
    <>
      {v.added + v.fixed === 0 ? (
        tr("pannelli.svi.nessuna_differenza")
      ) : (
        <>
          {v.added > 0 && (
            <span className="font-semibold text-danger">{tr("pannelli.svi.nuove", { count: v.added })}</span>
          )}
          {v.added > 0 && v.fixed > 0 && ", "}
          {v.fixed > 0 && (
            <span className="font-semibold text-ok">{tr("pannelli.svi.chiuse", { count: v.fixed })}</span>
          )}
        </>
      )}
      <span className="block text-[13px] text-muted">{rispetto(v)}</span>
    </>
  );
}

/** Il pulsante della riga: l'azione, se si può avviare, o la pagina del ramo. */
export function FaiSulRamo({ b }: { b: Ramo }) {
  const a = b.attention;
  if (!a) return null;
  if (a.action === "open")
    return b.url ? (
      <Apri url={b.url} label={b.kind === "pull_request" ? tr("pannelli.svi.apri_pr") : undefined} />
    ) : null;
  return (
    <Azione
      r={{
        kind: a.action,
        service: b.service_id,
        branch: b.ref,
        update: a.action === "merge_update" ? a.update : undefined,
      }}
      url={b.url}
      urlLabel={b.kind === "pull_request" ? tr("pannelli.svi.apri_pr") : undefined}
    />
  );
}

export function NomeRamo({ b }: { b: Ramo }) {
  return (
    <>
      {b.title && (
        <>
          <b className="block">{b.title}</b>
          <span className="block text-[13px] text-muted">
            {[
              b.number > 0 ? `#${b.number}` : "",
              b.state === "draft" ? tr("pannelli.svi.bozza") : "",
              b.origin === "bot" ? tr("pannelli.svi.automatica") : "",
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
      {b.target && <span className="text-[13px] text-muted"> {tr("pannelli.svi.verso", { target: b.target })}</span>}
      {b.environment && (
        <span className="block text-[13px] text-muted">
          {tr("pannelli.svi.alimenta", { env: nomeAmbiente(b.environment) })}
        </span>
      )}
      {b.attention && (
        <span className="block text-[13.5px] font-semibold text-flag" data-testid="attenzione">
          {testoAttenzione(b.attention)}
        </span>
      )}
    </>
  );
}

function Rami({ services }: { services: ServizioInSviluppo[] }) {
  return (
    <table className="tab-schede" data-testid="tabella-rami">
      <thead>
        <tr>
          <th scope="col" className="w-[34%]">
            {tr("pannelli.svi.col.ramo")}
          </th>
          <th scope="col">{tr("pannelli.svi.col.pipeline")}</th>
          <th scope="col">{tr("pannelli.svi.col.vulnerabilita")}</th>
          <th scope="col">{tr("pannelli.svi.col.in_attesa")}</th>
          <th scope="col">{tr("pannelli.svi.col.ultimo")}</th>
          <th scope="col">
            <span className="sr-only">{tr("pannelli.col.azione")}</span>
          </th>
        </tr>
      </thead>
      {services.map((s) => (
        <tbody key={s.id}>
          <tr className="gruppo">
            <td colSpan={6}>
              <span className="flex flex-wrap items-baseline gap-x-3.5">
                <NomeServizio name={s.name} app={s.application_ref} title={s.application} />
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
                <NomeRamo b={b} />
              </td>
              <td data-l={tr("pannelli.svi.col.pipeline")}>
                <div>
                  <EsitoPipeline p={b.pipeline} />
                </div>
              </td>
              <td data-l={tr("pannelli.vulnerabilita")}>
                <div>
                  <Differenza v={b.vulns} />
                </div>
              </td>
              <td data-l={tr("pannelli.svi.col.in_attesa")}>
                {b.updates > 0 ? <span className="tabular">{b.updates}</span> : <span className="text-muted">0</span>}
              </td>
              <td data-l={tr("pannelli.svi.col.ultimo")} className="whitespace-nowrap">
                {quando(b.last_at)}
              </td>
              <td className="fai">{b.attention ? <FaiSulRamo b={b} /> : null}</td>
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
  other: () => tr("pannelli.svi.altro_strumento"),
};

function VistaAggiornamenti({ app }: { app: string }) {
  const q = useQuery({
    queryKey: ["pannelli", "aggiornamenti", app],
    queryFn: () => pannelliApi.aggiornamenti({ application: app }),
    placeholderData: keepPreviousData,
  });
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
      <Sezione title={tr("pannelli.svi.agg.titolo")} note={tr("pannelli.svi.agg.nota")}>
        {pager.controls}
        {d.items.length === 0 ? (
          <p className="mt-4 mb-0 text-muted">{tr("pannelli.svi.agg.vuoto")}</p>
        ) : (
          <table className="tab-schede" data-testid="tabella-aggiornamenti">
            <thead>
              <tr>
                <th scope="col" className="w-[40%]">
                  {tr("pannelli.col.applicazione")}
                </th>
                <th scope="col">{tr("pannelli.svi.agg.chi")}</th>
                <th scope="col">{tr("pannelli.svi.agg.importanti")}</th>
                <th scope="col">{tr("pannelli.svi.agg.piccoli")}</th>
                <th scope="col">
                  <span className="sr-only">{tr("pannelli.col.azione")}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {pager.items.map((u) => (
                <tr key={u.service_id}>
                  <td className="intera">
                    <NomeServizio name={u.service} app={u.application_ref} />
                    <details className="text-[13.5px]">
                      <summary className="cursor-pointer text-muted">
                        {[
                          u.open > 0 ? tr("pannelli.svi.agg.aperte", { count: u.open }) : "",
                          u.pending > 0 ? tr("pannelli.svi.agg.in_attesa", { n: u.pending }) : "",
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
                                ` ${tr("pannelli.e_altri", { count: i.packages!.length - 3 })}`}
                              {i.state === "pending_approval"
                                ? `. ${tr("pannelli.svi.agg.in_coda")}`
                                : i.days > 0
                                  ? `. ${tr("pannelli.svi.agg.aperta", { count: i.days })}`
                                  : ""}
                            </span>
                          </li>
                        ))}
                      </ul>
                    </details>
                  </td>
                  <td data-l={tr("pannelli.svi.agg.chi")}>
                    {u.engines.map((e) => MOTORE[e]?.() ?? e).join(", ") || (
                      <span className="text-muted">{tr("pannelli.svi.agg.nessuno")}</span>
                    )}
                  </td>
                  <td data-l={tr("pannelli.svi.agg.importanti")} className="tabular">
                    {u.major}
                  </td>
                  <td data-l={tr("pannelli.svi.agg.piccoli")} className="tabular">
                    {u.minor}
                  </td>
                  <td className="fai">
                    <Azione
                      r={{ kind: "renovate", service: u.service_id }}
                      label={tr("vulnerabilita.rnv.azione.cerca")}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Sezione>
      <Sezione title={tr("pannelli.svi.img.titolo")} note={tr("pannelli.svi.img.nota")}>
        {d.images.length === 0 ? (
          <p className="mt-4 mb-0 text-muted">{tr("pannelli.svi.img.vuoto")}</p>
        ) : (
          <table className="tab-schede" data-testid="tabella-immagini">
            <thead>
              <tr>
                <th scope="col" className="w-[40%]">
                  {tr("pannelli.col.applicazione")}
                </th>
                <th scope="col">{tr("pannelli.svi.img.costruita")}</th>
                <th scope="col">{tr("pannelli.svi.img.chiude")}</th>
                <th scope="col">
                  <span className="sr-only">{tr("pannelli.col.azione")}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {d.images.map((i) => (
                <tr key={i.service_id}>
                  <td className="intera">
                    <NomeServizio name={i.service} app={i.application_ref} /> <Mono>{i.version}</Mono>
                  </td>
                  <td data-l={tr("pannelli.svi.img.costruita")}>
                    {tr("pannelli.svi.img.quando", { day: giorno(i.built_at), count: i.days })}
                  </td>
                  <td data-l={tr("pannelli.svi.img.chiude")}>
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
const fermo = (s: ServizioInSviluppo) =>
  s.branches.every(
    (b) =>
      b.lasting &&
      b.kind === "branch" &&
      !b.attention &&
      b.pipeline.state === "passed" &&
      b.vulns.analyzed &&
      b.vulns.added + b.vulns.fixed === 0,
  );

export function SviluppoPage({ search, onSearch }: { search: SviluppoSearch; onSearch: (s: SviluppoSearch) => void }) {
  const [regole, setRegole] = useState(false);
  const [mostra, setMostra] = useState(false);
  const app = search.app ?? "";
  const vista = search.vista ?? "rami";
  // L'elenco intero serve anche alla scelta dell'applicazione: il filtro si fa qui, senza richiamare il server.
  const q = useQuery({ queryKey: ["pannelli", "sviluppo"], queryFn: () => pannelliApi.sviluppo() });
  const d = q.data;
  const apps = [
    ...new Map(
      (d?.services ?? []).filter((s) => s.application_ref).map((s) => [s.application_ref!, s.application ?? s.name]),
    ),
  ].sort((a, b) => a[1].localeCompare(b[1]));
  const services = (d?.services ?? [])
    .filter((s) => !app || s.application_ref === app)
    .map((s) => ({
      ...s,
      branches: s.branches.filter(
        (b) =>
          (!search.chi || (search.chi === "robot") === (b.origin === "bot")) && (!search.attenzione || !!b.attention),
      ),
    }))
    .filter((s) => s.branches.length > 0);
  const filtrato = !!(app || search.chi || search.attenzione);
  // Chi non ha lavoro in corso sta dietro un pulsante, ma solo se resta qualcosa da vedere.
  const fermi = filtrato ? [] : services.filter(fermo);
  const raccolti = fermi.length > 1 && fermi.length < services.length;
  const page = usePages(
    raccolti && !mostra ? services.filter((s) => !fermi.includes(s)) : services,
    JSON.stringify([search, mostra]),
  );
  return (
    <Pannello aiuto={tr("pannelli.svi.intro")} title={tr("pannelli.sviluppo")} testid="pannello-sviluppo">
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-end gap-x-5 gap-y-3">
          <Scelta
            label={tr("pannelli.vista")}
            value={vista}
            onChange={(v) => onSearch({ ...search, vista: v === "aggiornamenti" ? v : undefined })}
            testid="sviluppo-vista"
            options={[
              { key: "rami", label: tr("pannelli.svi.vista.rami") },
              { key: "aggiornamenti", label: tr("pannelli.svi.vista.aggiornamenti") },
            ]}
          />
          {(apps.length > 1 || app) && (
            <label className="flex min-w-0 flex-col gap-1 text-[13px] text-muted">
              {tr("pannelli.col.applicazione")}
              <Select
                className="field py-1.5 text-fg"
                value={app}
                onChange={(e) => onSearch({ ...search, app: e.target.value || undefined })}
              >
                <option value="">{tr("governance.vulnerabilities.tutte_le_applicazioni")}</option>
                {app && !apps.some(([k]) => k === app) && <option value={app}>{app}</option>}
                {apps.map(([k, n]) => (
                  <option key={k} value={k}>
                    {n}
                  </option>
                ))}
              </Select>
            </label>
          )}
          {vista === "rami" && (
            <>
              <label className="flex min-w-0 flex-col gap-1 text-[13px] text-muted">
                {tr("pannelli.svi.chi")}
                <Select
                  className="field py-1.5 text-fg"
                  value={search.chi ?? ""}
                  onChange={(e) => onSearch({ ...search, chi: (e.target.value || undefined) as SviluppoSearch["chi"] })}
                >
                  <option value="">{tr("pannelli.svi.chi.tutti")}</option>
                  <option value="persone">{tr("pannelli.svi.chi.persone")}</option>
                  <option value="robot">{tr("pannelli.svi.chi.robot")}</option>
                </Select>
              </label>
              <label className="flex items-center gap-2 pb-1.5 text-[13.5px]">
                <input
                  type="checkbox"
                  checked={!!search.attenzione}
                  onChange={(e) => onSearch({ ...search, attenzione: e.target.checked || undefined })}
                />
                {tr("pannelli.svi.solo_attenzione")}
              </label>
            </>
          )}
        </div>
      </div>
      {vista === "aggiornamenti" ? (
        <VistaAggiornamenti app={app} />
      ) : (
        <div className="flex min-w-0 flex-col gap-3">
          <ErrorNote error={q.error} />
          {q.isPending && <Loading rows={6} />}
          {d && services.length === 0 && (
            <p className="m-0 max-w-[70ch] text-muted" data-testid="sviluppo-vuoto">
              {filtrato ? (
                tr("pannelli.svi.vuoto_filtri")
              ) : (
                <>
                  {tr("pannelli.svi.vuoto")}{" "}
                  <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link>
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
                onClick={() => setMostra((v) => !v)}
                data-testid="mostra-fermi"
              >
                {mostra ? tr("pannelli.svi.nascondi") : tr("pannelli.svi.mostra", { count: fermi.length })}
              </button>
            </p>
          )}
          {d?.truncated && <p className="m-0 text-[13.5px] text-flag">{tr("pannelli.troncato")}</p>}
          {d && (
            <div className="flex flex-col gap-1.5 text-[13.5px] text-muted">
              {d.closed + d.stale > 0 && (
                <p className="m-0" data-testid="rami-fuori">
                  {tr("pannelli.svi.fuori", { closed: d.closed, stale: d.stale, days: d.days })}{" "}
                  <button
                    type="button"
                    className="cursor-pointer border-0 bg-transparent p-0 text-accent underline"
                    onClick={() => setRegole(true)}
                  >
                    {tr("pannelli.svi.regole")}
                  </button>
                </p>
              )}
              {d.silent.length > 0 && !filtrato && (
                <p className="m-0">
                  {tr("pannelli.svi.muti", { count: d.silent.length })}{" "}
                  {d.silent
                    .slice(0, 12)
                    .map((a) => a.title || a.ref)
                    .join(", ")}
                  {d.silent.length > 12 && ` ${tr("pannelli.e_altri", { count: d.silent.length - 12 })}`}.{" "}
                  <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link>
                </p>
              )}
            </div>
          )}
        </div>
      )}
      {regole && d && (
        <Dialog title={tr("pannelli.svi.regole")} onClose={() => setRegole(false)} wide>
          <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5 text-[14px]">
            <li>{tr("pannelli.svi.regole.1")}</li>
            <li>{tr("pannelli.svi.regole.2")}</li>
            <li>{tr("pannelli.svi.regole.3", { days: d.days })}</li>
          </ul>
          <p className="m-0 text-[14px]">
            <Link to="/configurazione/devsecops">{tr("pannelli.svi.regole.dove")}</Link>
          </p>
        </Dialog>
      )}
    </Pannello>
  );
}
