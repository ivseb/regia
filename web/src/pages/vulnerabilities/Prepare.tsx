import { useFilteredPages } from "../../components/Pages";
// «Prepara le vulnerabilità» (internal/modules/devsecops/prepare.go): per ogni applicazione con
// servizi, la lista di controllo dei cinque passi perché Regia veda e governi le sue vulnerabilità
// (repository collegato, SBOM e scansione al rilascio, scansione settimanale, azioni consentite,
// Renovate), con lo stato del servizio più indietro, una frase su cosa vuol dire, il pulsante verso
// la pagina dove si fa il passo e i dettagli tecnici ripiegati. I pulsanti verso la configurazione
// compaiono solo a chi può usarla.
import { useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { UnmappedServices } from "../devsecops/PipelineGuide";
import { FlowHealth } from "./FlowHealth";
import { cveOnly, featureOn } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { crumbs } from "../../crumbs";
import { Select } from "../../select";
import { tr, type Key } from "../../i18n/core";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import {
  PREP_STEPS,
  paginaIntegrazione,
  prepareApi,
  riepilogo,
  type PrepApp,
  type PrepFacts,
  type PrepService,
  type PrepState,
  type PrepStep,
  type PrepStepKey,
  type PrepView,
} from "../../prepareApi";
import { day } from "./parts";
import { PipelineSnippet } from "./PipelineSnippet";
import { OP_KIND_NAME } from "./Operations";
import { EnvironmentsAndBranches, statoAmbienti } from "./EnvironmentsAndBranches";
import { dsoApi, type Config } from "../../devsecopsApi";

const STATE_MARK: Record<PrepState, string> = { done: "bg-ok", todo: "bg-flag", na: "bg-hair" };

const KIND_NAME: Record<string, string> = { github: "GitHub", gitea: "Gitea", gitlab: "GitLab" }; // i18n-ok: nomi di prodotto

/** Il nome di un passo. */
export function nomePasso(k: PrepStepKey | ""): string {
  return k ? tr(`prepare.passo.${k}`) : "";
}

/** Lo stato di un passo: un quadratino colorato e la parola. */
function Stato({ state }: { state: PrepState }) {
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-[12.5px] font-semibold" data-stato={state}>
      <span aria-hidden="true" className={`inline-block size-2.5 ${STATE_MARK[state]}`} />
      {tr(`prepare.stato.${state}`)}
    </span>
  );
}

/** Il servizio da cui viene lo stato del passo (il più indietro). */
function servizioDel(app: PrepApp, s: PrepStep): PrepService {
  return app.services.find((x) => x.name === s.service) ?? app.services[0];
}

const AZIONI = ["rescan", "prepare_fix"] as const;

/** Le azioni (tra «Rilancia l'analisi» e «Prepara la correzione») in un certo stato, per nome. */
function azioniIn(f: PrepFacts, state: string): string {
  return AZIONI.filter((k) => f[k] === state)
    .map((k) => `«${OP_KIND_NAME[k]}»`)
    .join(tr("prepare.motivo.actions.e"));
}

/** Il perché dello stato, a parole. */
function motivo(s: PrepStep, f: PrepFacts, recentDays: number): string {
  const repo = f.connector_repository || "—";
  const periodic = f.last_periodic_scan_at;
  // Per le azioni il motivo è quello del tipo più indietro: si nomina quale (o quali) dei due.
  const azioni = azioniIn(f, s.reason);
  // Il motivo viene dal server (prepare.go, PrepareStep.Reason): le chiavi sono nel catalogo.
  const out = [
    tr(`prepare.motivo.${s.key}.${s.reason}` as Key, {
      repo,
      day: day(periodic),
      days: recentDays,
      azioni,
      read: day(f.renovate_read_at),
    }),
  ];
  if (s.key === "actions" && s.state === "todo") {
    // L'altra azione: se è già pronta lo si dice; se è indietro per un altro motivo, anche quello.
    const altro = AZIONI.map((k) => f[k]).find((st) => st !== s.reason && st !== "ready");
    if (altro) out.push(tr(`prepare.motivo.actions.${altro}` as Key, { azioni: azioniIn(f, altro) }));
    else if (azioniIn(f, "ready")) out.push(tr("prepare.motivo.actions.gia_pronta", { azioni: azioniIn(f, "ready") }));
  }
  if (s.key === "renovate" && f.dependabot && (s.reason === "missing" || s.reason === "unknown"))
    out.push(tr("prepare.motivo.renovate.dependabot"));
  return out.join(" ");
}

/** Il collegamento alla pagina di un'integrazione, sulla scheda dei repository. */
function LinkIntegrazione({ kind, id, children }: { kind: string; id?: string | null; children: ReactNode }) {
  const search = { tab: "repository" as const, ...(id ? { integrazione: id } : {}) };
  const to = paginaIntegrazione(kind);
  if (to === "/configurazione/integrazioni/gitlab")
    return (
      <Link to={to} search={{ tab: "progetti", ...(id ? { integrazione: id } : {}) }} className="btn no-underline">
        {children}
      </Link>
    );
  return (
    <Link to={to} search={search} className="btn no-underline">
      {children}
    </Link>
  );
}

/** Il pulsante (o la nota per chi non può) del passo da fare. */
function Azione({ app, s, v }: { app: PrepApp; s: PrepStep; v: PrepView }) {
  if (s.state !== "todo") return null;
  const f = servizioDel(app, s).facts;
  const nota = (k: "connected" | "release_scan" | "weekly_scan" | "actions") => (
    <p className="m-0 text-[12.5px] text-muted">{tr(`prepare.chiedi.${k}`)}</p>
  );
  switch (s.key) {
    case "connected": {
      if (!v.can_connect) return nota("connected");
      if (f.integration_id)
        return (
          <LinkIntegrazione kind={f.integration_kind} id={f.integration_id}>
            {tr("prepare.azione.collega_repository")}
          </LinkIntegrazione>
        );
      const kinds = [...new Set(v.integrations.map((i) => i.kind))];
      if (kinds.length === 0) {
        return (
          <span className="flex flex-wrap gap-2">
            <Link to="/configurazione/integrazioni/github" className="btn no-underline">
              {tr("prepare.collega_github")}
            </Link>
            <Link to="/configurazione/integrazioni/gitea" className="btn no-underline">
              {tr("prepare.collega_gitea")}
            </Link>
            <Link to="/configurazione/integrazioni/gitlab" className="btn no-underline">
              {tr("prepare.collega_gitlab")}
            </Link>
          </span>
        );
      }
      return (
        <span className="flex flex-wrap gap-2">
          {kinds.map((k) => (
            <LinkIntegrazione key={k} kind={k}>
              {kinds.length > 1
                ? tr("prepare.azione.collega_su", { name: KIND_NAME[k] ?? k })
                : tr("prepare.azione.collega_repository")}
            </LinkIntegrazione>
          ))}
        </span>
      );
    }
    case "release_scan":
      if (s.reason === "profile_ready") return null;
      if (!v.can_policy) return nota("release_scan");
      return (
        <Link
          to="/configurazione/devsecops/politica"
          search={{ tab: "adozione" }}
          className="btn self-start no-underline"
        >
          {tr("prepare.azione.pipeline")}
        </Link>
      );
    case "weekly_scan":
      if (!v.can_token) return nota("weekly_scan");
      return (
        <Link to="/profilo" className="btn self-start no-underline">
          {tr("prepare.azione.token")}
        </Link>
      );
    case "actions":
      if (!v.can_actions) return nota("actions");
      return (
        <Link to="/configurazione/vulnerabilita" search={{ scheda: "azioni" }} className="btn self-start no-underline">
          {tr("prepare.azione.azioni")}
        </Link>
      );
    case "renovate":
      return (
        <Link
          to="/e/$key"
          params={{ key: app.application_key }}
          search={{ scheda: "produzione" }}
          className="btn self-start no-underline"
        >
          {tr("prepare.azione.renovate")}
        </Link>
      );
  }
}

type TecKey =
  | "integrazione"
  | "repository"
  | "associazione"
  | "profilo"
  | "legge"
  | "ultimo_rilascio"
  | "ricevuti"
  | "ultima_scansione"
  | "ultima_periodica"
  | "rescan"
  | "prepare_fix"
  | "renovate"
  | "pull_request"
  | "letto"
  | "dependabot";

/** I dati tecnici dietro un passo, ripiegati. */
function Tecnici({ s, f, servizio }: { s: PrepStep; f: PrepFacts; servizio: string }) {
  const yes = (b: boolean) => tr(b ? "prepare.tec.si" : "prepare.tec.no");
  const legge = [
    f.profile_reads_sbom && tr("prepare.tec.legge_sbom"),
    f.profile_reads_vulns && tr("prepare.tec.legge_scansione"),
  ]
    .filter(Boolean)
    .join(", ");
  const rows: [string, ReactNode][] = [];
  const add = (k: TecKey, val: ReactNode) => rows.push([tr(`prepare.tec.${k}`), val]);
  switch (s.key) {
    case "connected":
      add(
        "integrazione",
        f.integration_name ? `${f.integration_name} (${KIND_NAME[f.integration_kind] ?? f.integration_kind})` : "—",
      );
      add("repository", f.connector_repository ? <span className="font-mono">{f.connector_repository}</span> : "—");
      add("associazione", f.mapping_status ? <span className="font-mono">{f.mapping_status}</span> : "—");
      break;
    case "release_scan":
      add("profilo", f.profile || tr("prepare.tec.profilo_nessuno"));
      add("legge", legge || tr("prepare.tec.legge_niente"));
      add("ultimo_rilascio", f.last_release_at ? day(f.last_release_at) : tr("prepare.tec.mai"));
      add(
        "ricevuti",
        `${tr("prepare.tec.legge_sbom")}: ${yes(f.release_sbom)} · ${tr("prepare.tec.legge_scansione")}: ${yes(f.release_report)}`,
      );
      break;
    case "weekly_scan":
      add("ultima_scansione", f.last_scan_at ? day(f.last_scan_at) : tr("prepare.tec.mai"));
      add("ultima_periodica", f.last_periodic_scan_at ? day(f.last_periodic_scan_at) : tr("prepare.tec.mai"));
      break;
    case "actions":
      add("rescan", <span className="font-mono">{f.rescan}</span>);
      add("prepare_fix", <span className="font-mono">{f.prepare_fix}</span>);
      break;
    case "renovate":
      add("renovate", <span className="font-mono">{f.renovate}</span>);
      add("pull_request", tr(f.renovate_pull_request ? "prepare.tec.pull_request_si" : "prepare.tec.pull_request_no"));
      add("letto", f.renovate_read_at ? day(f.renovate_read_at) : tr("prepare.tec.mai"));
      add("dependabot", yes(f.dependabot));
      break;
  }
  return (
    <details className="text-[12.5px]">
      <summary className="cursor-pointer text-muted max-md:py-2.5">{tr("prepare.tecnici")}</summary>
      <dl className="m-0 mt-1.5 grid grid-cols-[max-content_minmax(0,1fr)] gap-x-3 gap-y-1">
        {rows.map(([k, val]) => (
          <div key={k} className="contents">
            <dt className="label text-muted">{k}</dt>
            <dd className="m-0 break-all">{val}</dd>
          </div>
        ))}
      </dl>
      {s.key === "weekly_scan" && (
        <div className="mt-2 flex flex-col gap-1.5">
          <p className="m-0 text-muted">{tr("prepare.tec.periodica_spiega")}</p>
          <PipelineSnippet kind={f.integration_kind} servizio={servizio} />
        </div>
      )}
    </details>
  );
}

/** Un passo dell'applicazione: stato, titolo, a cosa serve, perché, pulsante, dettagli. */
function Passo({ app, s, n, v }: { app: PrepApp; s: PrepStep; n: number; v: PrepView }) {
  const f = servizioDel(app, s).facts;
  const next = app.next_step === s.key;
  return (
    <li
      className={`flex flex-col gap-1.5 border-l-2 py-1 pl-3 ${next ? "border-accent" : "border-hair"}`}
      data-testid="prepara-passo"
      data-passo={s.key}
      data-stato={s.state}
    >
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="font-semibold">
          <span className="font-mono text-muted tabular">{n}.</span> {nomePasso(s.key)}
        </span>
        <Stato state={s.state} />
      </div>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr(`prepare.serve.${s.key}`)}</p>
      <p className="m-0 max-w-3xl text-[13px]">
        {motivo(s, f, v.recent_days)}
        {s.service && s.state !== "done" && <> {tr("prepare.nel_servizio", { service: s.service })}</>}
      </p>
      <Azione app={app} s={s} v={v} />
      <Tecnici s={s} f={f} servizio={servizioDel(app, s).name} />
    </li>
  );
}

/** Il dettaglio per servizio, ripiegato: un servizio per riga, lo stato di ogni passo. */
function PerServizio({ app }: { app: PrepApp }) {
  if (app.services.length < 2) return null;
  return (
    <details className="text-[12.5px]">
      <summary className="cursor-pointer text-muted max-md:py-2.5">{tr("prepare.per_servizio")}</summary>
      <div className="mt-1.5 overflow-x-auto">
        <table className="w-full border-collapse text-[12.5px]">
          <thead>
            <tr className="label h-8 text-left text-muted">
              <th scope="col" className="border-b-2 border-rule pr-3 font-semibold">
                {tr("prepare.col.servizio")}
              </th>
              {PREP_STEPS.map((k) => (
                <th key={k} scope="col" className="border-b-2 border-rule px-2 font-semibold">
                  {nomePasso(k)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {app.services.map((sv) => (
              <tr key={sv.id} className="border-b border-hair">
                <th scope="row" className="py-2 pr-3 text-left font-medium">
                  {sv.name}
                </th>
                {sv.steps.map((st) => (
                  <td key={st.key} className="px-2 py-2">
                    <Stato state={st.state} />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </details>
  );
}

const idApp = (app: PrepApp) => `prepara-${app.application_id}`;

/**
 * Il colpo d'occhio: un'applicazione per riga, un passo per colonna. Con molte applicazioni i
 * passi di ognuna sono ripiegati più sotto: dal nome qui si apre il dettaglio.
 */
function Matrice({ items, apri }: { items: PrepApp[]; apri: (app: PrepApp) => void }) {
  return (
    <div className="hidden min-w-0 max-w-full overflow-x-auto md:block" data-testid="prepara-matrice">
      <table className="w-full border-collapse text-[12.5px]">
        <thead>
          <tr className="label h-8 text-left align-bottom text-muted">
            <th scope="col" className="border-b-2 border-rule pr-3 pb-1 font-semibold">
              {tr("prepare.col.applicazione")}
            </th>
            {PREP_STEPS.map((k, i) => (
              <th key={k} scope="col" className="border-b-2 border-rule px-2 pb-1 font-semibold" title={nomePasso(k)}>
                <span className="font-mono tabular">{i + 1}.</span>{" "}
                <span className="max-md:sr-only">{nomePasso(k)}</span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {items.map((a) => (
            <tr key={a.application_id} className="border-b border-hair" data-app={a.application_key}>
              <th scope="row" className="py-1.5 pr-3 text-left font-medium">
                <a href={`#${idApp(a)}`} onClick={() => apri(a)}>
                  {a.application}
                </a>
              </th>
              {a.steps.map((st) => (
                <td key={st.key} className="px-2 py-1.5" data-stato={st.state}>
                  <span
                    className="inline-flex items-center gap-1.5 whitespace-nowrap"
                    title={`${nomePasso(st.key)}: ${tr(`prepare.stato.${st.state}`)}`}
                  >
                    <span aria-hidden="true" className={`inline-block size-2.5 ${STATE_MARK[st.state]}`} />
                    <span className={st.state === "todo" ? "font-semibold" : "text-muted"}>
                      {tr(`prepare.stato_breve.${st.state}`)}
                    </span>
                  </span>
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** Un'applicazione: nome, team, pronta o prossimo passo, i cinque passi (ripiegabili). */
function Applicazione({ app, v, aperta, cambia }: { app: PrepApp; v: PrepView; aperta: boolean; cambia: () => void }) {
  const titleId = idApp(app);
  const bodyId = `${titleId}-passi`;
  return (
    <section
      className="flex min-w-0 scroll-mt-4 flex-col gap-3 border border-hair px-3 py-3 [overflow-wrap:anywhere] md:px-4"
      aria-labelledby={titleId}
      data-testid="prepara-app"
      data-app={app.application_key}
      data-pronta={app.ready}
    >
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h2 id={titleId} className="m-0 scroll-mt-4 text-[16px] font-bold">
          <Link to="/e/$key" params={{ key: app.application_key }}>
            {app.application}
          </Link>
        </h2>
        <span className="text-[12.5px] text-muted">
          {app.team ?? tr("prepare.senza_team")} · {tr("prepare.servizi", { count: app.services.length })}
        </span>
        <span className="w-full text-[12.5px] tabular md:hidden">
          {tr("prepare.completati", { n: app.steps.filter((s) => s.state === "done").length, total: app.steps.length })}
        </span>
        <span className="flex w-full min-w-0 flex-wrap items-baseline gap-x-3 text-[12.5px] font-semibold md:ml-auto md:w-auto">
          {app.ready ? (
            <Stato state="done" />
          ) : !app.next_step ? (
            tr("oversight.missingTeam")
          ) : (
            tr("prepare.prossimo", { step: nomePasso(app.next_step) })
          )}
          <button
            type="button"
            className="touch-44 font-normal text-accent underline"
            aria-expanded={aperta}
            aria-controls={bodyId}
            onClick={cambia}
            data-testid="prepara-apri"
          >
            {tr(aperta ? "prepare.chiudi_passi" : "prepare.apri_passi")}
          </button>
        </span>
      </div>
      <div id={bodyId} hidden={!aperta} className="flex flex-col gap-3">
        <ol
          className="m-0 flex list-none flex-col gap-3 p-0"
          aria-label={tr("prepare.passi", { app: app.application })}
        >
          {app.steps.map((s, i) => (
            <Passo key={s.key} app={app} s={s} n={i + 1} v={v} />
          ))}
        </ol>
        <PerServizio app={app} />
      </div>
    </section>
  );
}

/** Lo stato degli ambienti in una riga: riconosciuti, da rivedere, ignorati. */
function statoInParole(c: Config): string {
  if (c.environments.length === 0) return tr("environments.rami.stato_vuoto");
  const st = statoAmbienti(c.environments);
  const parti = [tr("environments.rami.stato_riconosciuti", { count: st.riconosciuti })];
  if (st.daRivedere) parti.push(tr("environments.rami.stato_da_rivedere", { count: st.daRivedere }));
  if (st.ignorati) parti.push(tr("environments.rami.stato_ignorati", { count: st.ignorati }));
  return parti.join(", ");
}

/** «Ambienti e rami» per tutta l'organizzazione: aperta se c'è un ambiente da rivedere. */
function AmbientiOrganizzazione({ c }: { c: Config }) {
  const [aperta, setAperta] = useState(() => statoAmbienti(c.environments).daRivedere > 0);
  const id = "prepara-ambienti-e-rami";
  return (
    <section className="flex flex-col gap-2" aria-label={tr("environments.rami.titolo")} data-testid="prepara-ambienti">
      <SectionTitle
        aside={
          <button
            type="button"
            className="touch-44 text-[12.5px] text-accent underline"
            aria-expanded={aperta}
            aria-controls={id}
            onClick={() => setAperta((x) => !x)}
          >
            {tr(aperta ? "environments.rami.chiudi" : "environments.rami.apri")}
          </button>
        }
      >
        {tr("environments.rami.titolo")}
      </SectionTitle>
      <p className="m-0 border-l-2 border-rule pl-3 text-[13.5px] tabular">
        {statoInParole(c)}
        <span className="text-muted"> · {tr("environments.rami.per_tutti")}</span>
      </p>
      <div id={id} hidden={!aperta}>
        {aperta && <EnvironmentsAndBranches c={c} titolo={false} />}
      </div>
    </section>
  );
}

export function PreparaPage() {
  const [team, setTeam] = useState("");
  const [soloDaFare, setSoloDaFare] = useState(false);
  const q = useQuery({ queryKey: ["vuln-prepare", team], queryFn: () => prepareApi.view(team) });
  const me = useMe().data;
  const focus = cveOnly(me);
  const operations = featureOn(me, "operations");
  const [picked, choose] = useState<"observe" | "govern" | "automate">(focus ? "observe" : "automate");
  const goal = picked === "automate" && !operations ? "observe" : picked;
  const v = focus && q.data ? { ...q.data, can_connect: false, can_policy: false, can_actions: false } : q.data;
  const portfolio = useMemo(
    () =>
      (v?.items ?? []).map((a): PrepApp => {
        if (goal === "automate") return a;
        const steps = a.steps.map((s) =>
          (goal === "observe" && s.key !== "weekly_scan") ||
          (goal === "govern" && s.key !== "weekly_scan" && s.key !== "release_scan")
            ? { ...s, state: "na" as const }
            : s,
        );
        const next = steps.find((s) => s.state === "todo");
        return { ...a, steps, ready: !next && (goal !== "govern" || !!a.team_id), next_step: next?.key ?? "" };
      }),
    [v, goal],
  );
  const items = portfolio.filter((a) => !soloDaFare || !a.ready);
  const slice = useFilteredPages(
    items,
    (a) => [a.application, a.application_key, a.team, ...a.services.flatMap((s) => [s.name, s.repository])],
    12,
    -1,
    team + soloDaFare + goal,
  );
  const r = riepilogo(portfolio);
  const unassigned = goal === "govern" && portfolio.some((a) => !a.team_id);
  // Con poche applicazioni i passi restano aperti; con tante si parte dalla matrice e si apre
  // quella che interessa (null = nessuna scelta ancora: vale la regola delle poche).
  const [aperte, setAperte] = useState<Set<string> | null>(null);
  const POCHE = 3;
  const eAperta = (id: string) => (aperte ? aperte.has(id) : items.length <= POCHE);
  const cambia = (id: string, on?: boolean) =>
    setAperte((cur) => {
      const next = new Set(cur ?? (items.length <= POCHE ? items.map((a) => a.application_id) : []));
      if (on ?? !next.has(id)) next.add(id);
      else next.delete(id);
      return next;
    });
  // La configurazione degli ambienti: chi non la può leggere non vede la sezione.
  const cfg = useQuery({ queryKey: ["dso-config"], queryFn: dsoApi.config, enabled: !focus, retry: false });
  return (
    <>
      <PageHeader
        path={crumbs("devsecops", "vulnerabilities")}
        title={tr("prepare.titolo")}
        actions={
          <Link to="/devsecops/vulnerabilita" className="btn no-underline">
            {tr("prepare.torna")}
          </Link>
        }
      />
      <div className="flex max-w-5xl flex-col gap-6 px-4 pb-24 md:px-7" data-testid="prepara-vulnerabilita">
        <FlowHealth />
        <UnmappedServices />
        <p className="m-0 max-w-3xl text-muted">{tr("prepare.intro")}</p>
        {!focus && cfg.data && <AmbientiOrganizzazione c={cfg.data} />}
        <ErrorNote error={q.error} />
        {q.isPending && <Loading rows={4} />}
        {v && (
          <>
            <section className="flex flex-col gap-2" data-testid="adoption-goal">
              <SectionTitle>{tr("oversight.goal")}</SectionTitle>
              <div className="flex flex-wrap gap-2">
                {(["observe", "govern", "automate"] as const).map(
                  (k) =>
                    (operations || k !== "automate") && (
                      <button type="button" className="btn" aria-pressed={goal === k} key={k} onClick={() => choose(k)}>
                        {tr(
                          k === "observe"
                            ? "oversight.observe"
                            : k === "govern"
                              ? "oversight.govern"
                              : "oversight.automate",
                        )}
                      </button>
                    ),
                )}
              </div>
              <p className="m-0 max-w-3xl">
                {tr(
                  goal === "observe"
                    ? "oversight.observeNote"
                    : goal === "govern"
                      ? "oversight.governNote"
                      : "oversight.automateNote",
                )}
              </p>
              <p className="m-0 max-w-3xl text-sm text-muted">{tr("oversight.stepsNote")}</p>
            </section>
            <section
              className="flex flex-col gap-2"
              aria-label={tr("prepare.riepilogo.titolo")}
              data-testid="prepara-riepilogo"
            >
              <SectionTitle>{tr("prepare.riepilogo.titolo")}</SectionTitle>
              <p className="m-0 border-l-2 border-rule pl-3 text-[15px] font-semibold tabular">
                {tr("prepare.riepilogo.pronte", { ready: r.ready, count: r.total })}
              </p>
              {r.total > 0 && (
                <p className="m-0 border-l-2 border-rule pl-3 text-[13.5px]">
                  {unassigned
                    ? tr("oversight.missingTeam")
                    : r.most
                      ? tr("prepare.riepilogo.manca", { step: nomePasso(r.most), count: r.mostCount })
                      : tr("prepare.riepilogo.tutto_fatto")}
                </p>
              )}
              {v.truncated && (
                <p className="m-0 text-[12.5px] text-flag">{tr("prepare.troncato", { max: v.items.length })}</p>
              )}
            </section>
            <section
              className="flex flex-wrap items-end gap-x-5 gap-y-2 border-b border-hair pb-4"
              aria-label={tr("prepare.filtri")}
            >
              <label className="flex min-w-[220px] flex-col gap-1">
                <span className="label text-muted">{tr("prepare.filtro.team")}</span>
                <Select className="field py-1.5" value={team} onChange={(e) => setTeam(e.target.value)}>
                  <option value="">{tr("prepare.filtro.tutti")}</option>
                  <option value="none">{tr("prepare.filtro.senza_team")}</option>
                  {v.teams.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name}
                    </option>
                  ))}
                </Select>
              </label>
              <label className="flex items-center gap-2 pb-1.5 text-[13px]">
                <input
                  type="checkbox"
                  className="size-4"
                  checked={soloDaFare}
                  onChange={(e) => setSoloDaFare(e.target.checked)}
                />
                {tr("prepare.filtro.da_fare")}
              </label>
            </section>
            {v.items.length === 0 && !team && (
              <div className="flex flex-col gap-2">
                <p className="m-0 max-w-3xl text-muted">{tr("prepare.vuoto")}</p>
                {v.can_connect && (
                  <span className="flex flex-wrap gap-2">
                    <Link to="/configurazione/integrazioni/github" className="btn no-underline">
                      {tr("prepare.collega_github")}
                    </Link>
                    <Link to="/configurazione/integrazioni/gitea" className="btn no-underline">
                      {tr("prepare.collega_gitea")}
                    </Link>
                    <Link to="/configurazione/integrazioni/gitlab" className="btn no-underline">
                      {tr("prepare.collega_gitlab")}
                    </Link>
                  </span>
                )}
              </div>
            )}
            {(v.items.length > 0 || team) && items.length === 0 && (
              <p className="m-0 text-muted">{tr("prepare.vuoto_filtro")}</p>
            )}
            {soloDaFare && (
              <p className="m-0 text-[13px] tabular" role="status">
                {tr("prepare.visibili", { shown: items.length, total: v.items.length })}
              </p>
            )}
            {slice.controls}
            {slice.items.length > 1 && (
              <Matrice
                items={slice.items.map((a) => v.items.find((o) => o.application_id === a.application_id) ?? a)}
                apri={(a) => cambia(a.application_id, true)}
              />
            )}
            {slice.items.map((a) => (
              <Applicazione
                key={a.application_id}
                app={{ ...a, steps: v.items.find((o) => o.application_id === a.application_id)?.steps ?? a.steps }}
                v={v}
                aperta={eAperta(a.application_id)}
                cambia={() => cambia(a.application_id)}
              />
            ))}
          </>
        )}
      </div>
    </>
  );
}
