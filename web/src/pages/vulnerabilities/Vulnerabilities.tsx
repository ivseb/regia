import { useHistoryPage } from "../../components/HistoryPages";
// Vulnerabilità, viste di dettaglio (/devsecops/vulnerabilities?view=…): l'elenco completo con le azioni in
// blocco, la ricerca per CVE, le correzioni giudicate, le decisioni (eccezioni e dichiarazioni VEX), le campagne
// e le azioni chieste ai repository. Si parte da devsecops/Interventions.tsx, che dice che cosa fare.
// I dati vengono dai report delle pipeline: Regia non esegue scansioni.
import { Select } from "../../components/select";
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { Markdown } from "../../components/markdown";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  SEVERITIES,
  SEV_NAME,
  STAGE_NAME,
  vulnApi,
  type Dashboard,
  type Detail,
  type Exception,
  type Filters,
  type Item,
} from "../../api/vulnApi";
import { PageHeader, useMe } from "../../shell";
import { featureOn } from "../../modules";
import { reads } from "../../lib/reads";
import { Criticality, ErrorNote, SectionTitle, ago } from "../../components/ui";
import { useNarrow } from "../../components/timeline";
import { Dialog } from "../../components/work-ui";
import { ProblemActions } from "../../components/ProblemActions";
import { tr } from "../../i18n/core";
import { crumbs } from "../../lib/crumbs";
import { DevsecopsTabs } from "../../components/portfolio-ui";
import { Due, SEV_MARK, Segni, SevBadge, day, epssText } from "./parts";
import { StageBar } from "./Stages";
import { waiversApi } from "../../api/waiversApi";
import { PerCVE, type CVEStage } from "./PerCVE";
import { StatementsRegistry } from "./Triage";
import { Fixes, VulnerabilityFixes, type FixStage } from "./Fixes";
import { Operations, PrepareFix } from "./Operations";
import { Advisory } from "./Advisory";
import { DependencyPath } from "./DependencyPath";
import { mergeSameCVE, elsewhereGrouped } from "./vulnRemedies";
import { VulnCampaigns } from "./VulnCampaigns";
import type { CVEFilters } from "../../api/vulnApi";
import { RiskChoice } from "./RiskChoice";
import { openView, sourceOf, withFilter, withoutFilters, type Vista, type VulnSearch } from "./vulnSearch";
import { useAddressText } from "../../lib/useAddressText";
import {
  ALL_ENVS,
  ChosenEnvironment,
  ThirdPartyLabel,
  SourceFilter,
  useEnvironment,
  useSource,
  environmentName,
} from "../../components/environments";
import { ImportResults } from "./ImportResults";
import { FixFinding, NewFinding, RilievoInfo } from "./ManualFinding";
import { CodeFindingLine, FindingFacts, inCode, isKind, KindFilter, kindName } from "./FindingKind";
import { AssignDialog } from "../devsecops/Assign";
import { WhoCanDoIt } from "../../components/WhoCanDoIt";
import { ConfirmReason } from "../../components/ConfirmReason";

// ---------------------------------------------------------------------
// Dettaglio di una vulnerabilità

const EVENT_TEXT: Record<string, string> = {
  get take() {
    return tr("governance.vulnerabilities.presa_in_carico");
  },
  get start() {
    return tr("governance.vulnerabilities.put_in_fix");
  },
  get resolve() {
    return tr("governance.vulnerabilities.marked_as_resolved");
  },
  get reopen() {
    return tr("governance.vulnerabilities.reopened");
  },
  get assign() {
    return tr("governance.vulnerabilities.assigned");
  },
  get false_positive() {
    return tr("governance.vulnerabilities.marked_as_false_positive");
  },
  get closed_auto() {
    return tr("governance.vulnerabilities.closed_no_longer_appears_in");
  },
  get reopened_auto() {
    return tr("governance.vulnerabilities.reopened_and_reappeared_in_reports");
  },
  get escalation() {
    return tr("governance.vulnerabilities.escalation_alert");
  },
  get exception_requested() {
    return tr("governance.vulnerabilities.exception_requested");
  },
  get exception_approved() {
    return tr("governance.vulnerabilities.exception_approved");
  },
  get exception_rejected() {
    return tr("governance.vulnerabilities.exception_not_approved");
  },
  get exception_expired() {
    return tr("governance.vulnerabilities.exception_expired");
  },
  get exception_revoked() {
    return tr("governance.vulnerabilities.exception_revoked");
  },
  get vex() {
    return tr("vulnerabilities.evento.vex");
  },
  get exploited() {
    return tr("vulnerabilities.evento.exploited");
  },
  get vex_ended() {
    return tr("vulnerabilities.evento.vex_ended");
  },
  get fix_attempt() {
    return tr("vulnerabilities.evento.fix_attempt");
  },
  get fix_decision() {
    return tr("vulnerabilities.evento.fix_decision");
  },
  get fix_withdrawn() {
    return tr("vulnerabilities.evento.fix_withdrawn");
  },
  get campaign() {
    return tr("vulnerabilities.evento.campaign");
  },
  get manual_created() {
    return tr("findings.evento");
  },
  get manual_edited() {
    return tr("findings.event_corrected");
  },
};

function DetailPanel({ id, canAct, canSecure }: { id: string; canAct: boolean; canSecure: boolean }) {
  const [msg, setMsg] = useState("");
  const events = useHistoryPage(id);
  const d = useQuery({ queryKey: ["vuln-item", id, events.params], queryFn: () => vulnApi.item(id, events.params) });
  const x: Detail | undefined = d.data;
  return (
    <div className="flex flex-col gap-3 border-t border-hair bg-sel/40 px-3 py-3 md:px-4">
      <ErrorNote error={d.error} />
      {!x && !d.error && <p className="m-0 text-muted">{tr("governance.vulnerabilities.carico")}</p>}
      {x && (
        <div className="grid grid-cols-1 gap-x-8 gap-y-4 md:grid-cols-2">
          <div className="flex min-w-0 flex-col gap-2 text-[13px]">
            <div className="flex flex-wrap gap-x-5 gap-y-1">
              <span>
                <span className="label mr-1.5 text-muted">{tr("governance.devsecops.servizio")}</span>
                {x.service ?? "—"}
              </span>
              <span>
                <span className="label mr-1.5 text-muted">
                  {tr(inCode(x) ? "vulnerabilities.kind.label" : "governance.vulnerabilities.layer")}
                </span>
                {inCode(x)
                  ? kindName(x.category ?? "")
                  : x.layer === "image"
                    ? tr("vulnerabilities.detailView.image_layer")
                    : x.layer === "app"
                      ? tr("vulnerabilities.detailView.application_layer")
                      : "—"}
              </span>
              <span>
                <span className="label mr-1.5 text-muted">{tr("governance.vulnerabilities.first_detection")}</span>
                {day(x.first_seen)}
              </span>
              {x.sla_days != null && (
                <span>
                  <span className="label mr-1.5 text-muted">SLA</span>
                  {tr("governance.vulnerabilities.sla_days", { count: x.sla_days })}
                </span>
              )}
            </div>
            {(x.kev || x.epss != null) && (
              <div className="flex flex-wrap gap-x-5 gap-y-1">
                {x.kev && (
                  <span className="font-semibold text-danger" title={tr("vulnerabilities.kev.title")}>
                    {tr("vulnerabilities.kev.label")}
                  </span>
                )}
                {x.epss != null && (
                  <span title={tr("vulnerabilities.epss.title")}>
                    <span className="label mr-1.5 text-muted">{tr("vulnerabilities.epss.etichetta")}</span>
                    {epssText(x.epss)}
                  </span>
                )}
              </div>
            )}
            {x.statement && (
              <span className="text-[12.5px]">
                <span className="label text-muted">{tr("vulnerabilities.dettaglio.triage")}</span>{" "}
                <span className="font-mono font-semibold">{x.statement}</span>
                {" · "}
                {x.statement_status === "not_affected"
                  ? tr("vulnerabilities.risposta.not_affected")
                  : tr("vulnerabilities.risposta.affected")}
              </span>
            )}
            {x.manual ? (
              <>
                <RilievoInfo manual={x.manual} />
                {canSecure && !CHIUSE.includes(x.stage) && <FixFinding x={x} />}
              </>
            ) : (
              <>
                <FindingFacts it={x} />
                <Advisory items={[x]} />
                {!inCode(x) && <DependencyPath path={x.path} />}
              </>
            )}
            {x.phases && <StageBar p={x.phases} />}
            {x.aliases.length > 0 && (
              <span className="text-[12.5px] text-muted">
                {tr("governance.vulnerabilities.anche")} <span className="font-mono">{x.aliases.join(", ")}</span>
              </span>
            )}
            {x.application_key && (
              <Link
                to="/e/$key"
                params={{ key: x.application_key }}
                search={{ tab: "production" }}
                className="self-start text-[12.5px]"
              >
                {tr("governance.vulnerabilities.open_in_production", { application: x.application ?? "" })}
              </Link>
            )}
            {x.exceptions.length > 0 && (
              <div className="flex flex-col gap-1">
                <span className="label text-muted">{tr("governance.vulnerabilities.exceptions")}</span>
                {x.exceptions.map((e) => (
                  <div key={e.id} className="text-[12.5px]">
                    <span className="font-mono font-semibold">{e.key}</span>{" "}
                    {tr("governance.vulnerabilities.until_date", { p: EXC_STATUS[e.status], day: day(e.until) })}
                    {e.risk_key && (
                      <>
                        {" "}
                        {tr("governance.vulnerabilities.rischio")}{" "}
                        <Link to="/e/$key" params={{ key: e.risk_key }}>
                          {e.risk_key}
                        </Link>
                      </>
                    )}
                    <div className="text-muted">
                      <Markdown text={e.reason} />
                    </div>
                  </div>
                ))}
              </div>
            )}
            {x.fixes && <VulnerabilityFixes fixes={x.fixes} />}
            {!inCode(x) && <PrepareFix origin={x.application_origin} finding={id} />}
            {x.others.length > 0 && (
              <div className="flex flex-col gap-1">
                <span className="label text-muted">
                  {tr("governance.vulnerabilities.same_vulnerability_elsewhere")}
                </span>
                {elsewhereGrouped(x.others).map((o) => (
                  <span key={o.nome} className="text-[12.5px]">
                    {o.nome} <span className="text-muted">· {o.packages.join(", ")}</span>
                  </span>
                ))}
              </div>
            )}
            {canAct && (
              <div
                className="flex flex-col gap-2 border-t border-hair pt-2"
                role="group"
                aria-label={tr("vulnerabilities.detailView.azioni")}
                data-testid="azioni-dettaglio"
              >
                {msg && (
                  <p role="status" className="m-0 border-l-2 border-accent bg-sel px-3 py-2 text-[13px]">
                    {msg}{" "}
                    <button type="button" className="ml-2 text-[12px] text-muted underline" onClick={() => setMsg("")}>
                      {tr("governance.vulnerabilities.close")}
                    </button>
                  </p>
                )}
                <Azioni
                  ids={[id]}
                  canSecure={canSecure}
                  stage={CHIUSE.includes(x.stage) ? "closed" : "open"}
                  current={x.stage}
                  onDone={setMsg}
                />
              </div>
            )}
            {x.must_revoke && <p className="m-0 text-muted">{tr("vulnerabilities.kind.must_revoke")}</p>}
            <ProblemActions
              kind="finding"
              refKey={id}
              actions={x.must_revoke ? ["work_item"] : ["work_item", "exception"]}
              canException={canAct}
            />
          </div>
          <div className="flex min-w-0 flex-col gap-1.5">
            <span className="label text-muted">{tr("governance.vulnerabilities.storia")}</span>
            {events.controls(x.event_page?.total, d.isFetching)}
            {x.events.length === 0 && (
              <span className="text-[12.5px] text-muted">
                {tr("governance.vulnerabilities.no_transition_and_opened_by")}
              </span>
            )}
            <ol className="m-0 flex list-none flex-col gap-1 p-0">
              {x.events.map((e, i) => (
                <li key={i} className="grid grid-cols-[88px_minmax(0,1fr)] gap-2 text-[12.5px]">
                  <span className="text-muted tabular">{day(e.at)}</span>
                  <div>
                    {EVENT_TEXT[e.kind] ?? e.kind}
                    {e.actor && <span className="text-muted"> · {e.actor}</span>}
                    {e.note && (
                      <div className="text-muted">
                        <Markdown text={e.note} />
                      </div>
                    )}
                  </div>
                </li>
              ))}
            </ol>
          </div>
        </div>
      )}
    </div>
  );
}

/** Gli stadi di una vulnerabilità chiusa: per loro l'unica azione è riaprirla (gli stessi dell'elenco «Chiuse e risolte»). */
const CHIUSE: string[] = ["resolved", "closed", "false_positive", "not_affected"];

const EXC_STATUS: Record<string, string> = {
  get pending() {
    return tr("governance.vulnerabilities.in_approval");
  },
  get approved() {
    return tr("governance.vulnerabilities.in_force");
  },
  get rejected() {
    return tr("governance.vulnerabilities.not_approved");
  },
  get expired() {
    return tr("governance.vulnerabilities.scaduta");
  },
  get revoked() {
    return tr("governance.vulnerabilities.revoked");
  },
  get renewed() {
    return tr("governance.vulnerabilities.renewed");
  },
};

// ---------------------------------------------------------------------
// Elenco

/**
 * «C'è una PR che la chiude»: un aggiornamento delle dipendenze aperto sullo stesso servizio tocca
 * il pacchetto della vulnerabilità. Si mostra il primo (con la versione verso cui porta, se nota),
 * gli altri come numero; il segno sta sotto il pacchetto e non allarga la riga sul telefono.
 */
function OpenPR({ updates }: { updates?: Item["updates"] }) {
  if (!updates || updates.length === 0) return null;
  const u = updates[0];
  const testo = u.to
    ? tr("vulnerabilities.schede.pr_open_towards", { to: u.to })
    : tr("vulnerabilities.schede.pr_open");
  const title = tr("vulnerabilities.schede.pr_title", { title: u.title });
  return (
    <span className="mt-1 flex min-w-0 flex-wrap items-center gap-x-2 text-[11.5px]" data-testid="pr-aperta">
      {u.url ? (
        <a
          href={u.url}
          target="_blank"
          rel="noopener noreferrer"
          title={title}
          className="min-w-0 break-words border border-ok px-1.5 font-semibold text-ok no-underline"
        >
          {testo}
        </a>
      ) : (
        <span title={title} className="min-w-0 break-words border border-ok px-1.5 font-semibold text-ok">
          {testo}
        </span>
      )}
      {updates.length > 1 && (
        <span className="text-muted tabular">
          {tr("vulnerabilities.schede.pr_others", { count: updates.length - 1 })}
        </span>
      )}
    </span>
  );
}

/** Dove gira: gli ambienti con la versione del servizio che contiene la vulnerabilità. */
function WhereItRuns({ where }: { where?: Item["where"] }) {
  if (!where) return null;
  if (where.length === 0)
    return (
      <span className="block text-muted" data-testid="dove-gira">
        {tr("environments.vuln.riga.does_not_run")}
      </span>
    );
  return (
    <span className="block" data-testid="dove-gira">
      {tr("governance.vulnerabilities.runs_in")}{" "}
      {where.map((w, i) => (
        <span key={w.environment}>
          {i > 0 && " · "}
          <span className={w.production ? "font-semibold" : ""}>{environmentName(w.environment)}</span>{" "}
          <span className="font-mono tabular">{w.version}</span>
        </span>
      ))}
    </span>
  );
}

/**
 * Con un ambiente scelto l'elenco comprende le vulnerabilità già chiuse secondo la produzione
 * (risolte, o chiuse da sole perché la versione in produzione non le ha più) che girano ancora
 * lì: una nota discreta lo dice. Con tutti gli ambienti vale per qualunque posto in cui gira.
 */
function EnvironmentNote({ it, env }: { it: Item; env: string }) {
  if (!env) return null;
  const auto = it.stage === "closed" && it.closed_reason === "auto";
  if (!auto && it.stage !== "resolved") return null;
  if (env === ALL_ENVS) {
    if (!it.where?.length) return null;
    return (
      <span className="block text-[11.5px] text-muted" data-testid="corretta-altrove">
        {auto ? tr("environments.vuln.riga.fixed_elsewhere") : tr("environments.vuln.riga.resolved_runs_here")}
      </span>
    );
  }
  const here = it.where?.find((w) => w.environment.toLowerCase() === env.toLowerCase());
  if (!here || here.production) return null;
  return (
    <span className="block text-[11.5px] text-muted" data-testid="corretta-in-produzione">
      {auto ? tr("environments.vuln.riga.fixed_in_prod") : tr("environments.vuln.riga.resolved_runs_here")}
    </span>
  );
}

function Row({
  it,
  altri,
  soon,
  selected,
  onSelect,
  canAct,
  canSecure,
  narrow,
  open,
  onOpen,
  env,
}: {
  it: Item;
  altri: Item[];
  soon: number;
  selected: boolean;
  onSelect: () => void;
  canAct: boolean;
  canSecure: boolean;
  narrow: boolean;
  open: boolean;
  onOpen: () => void;
  env: string;
}) {
  return (
    <li className={`border-b border-hair ${selected ? "bg-sel" : ""}`}>
      <div className="grid grid-cols-[22px_minmax(0,1fr)] items-start gap-x-2 gap-y-1 px-1 py-2.5 md:grid-cols-[22px_minmax(0,1.2fr)_minmax(0,1.3fr)_minmax(0,1fr)_150px] md:gap-x-4">
        {canAct ? (
          <input
            type="checkbox"
            aria-label={tr("governance.vulnerabilities.select", { cve: it.cve })}
            className="mt-1 size-4"
            checked={selected}
            onChange={onSelect}
          />
        ) : (
          <span />
        )}
        <div className="min-w-0">
          <button
            type="button"
            aria-expanded={open}
            onClick={onOpen}
            className="flex cursor-pointer flex-wrap items-baseline gap-x-2 border-0 bg-transparent p-0 text-left text-fg"
          >
            <span className="font-mono text-[13px] font-semibold text-accent">{it.cve}</span>
            <SevBadge sev={it.severity} />
          </button>
          {inCode(it) ? (
            <CodeFindingLine it={it} />
          ) : (
            <span className="block min-w-0 text-[12.5px]">
              <span className="font-medium">{it.package ?? "—"}</span>{" "}
              <span className="font-mono tabular text-muted">{it.version}</span>
              {it.base_image && (
                <span className="block text-muted">
                  {tr("vulnerabilities.kind.base_image")} <span className="font-mono">{it.base_image}</span>
                </span>
              )}
              {it.fixed_in ? (
                <span className="block text-ok">
                  {tr("governance.vulnerabilities.fix_with")} <span className="font-mono">{it.fixed_in}</span>
                </span>
              ) : (
                <span className="block text-muted">{tr("governance.devsecops.no_fix_available")}</span>
              )}
            </span>
          )}
          {altri.length > 0 && (
            <span
              className="mt-0.5 block min-w-0 break-words text-[12.5px] text-muted"
              data-testid="stessa-cve-altri-pacchetti"
            >
              {tr("remedies.same_cve", { count: altri.length })}{" "}
              <span className="font-medium text-fg">{altri.map((a) => a.package ?? "—").join(", ")}</span>
            </span>
          )}
          <Segni kev={it.kev} epss={it.epss} statement={it.statement} statementStatus={it.statement_status} />
          <OpenPR updates={it.updates} />
        </div>
        <div className={`min-w-0 text-[12.5px] ${narrow ? "col-start-2" : ""}`}>
          {it.application_key ? (
            <>
              <Link
                to="/e/$key"
                params={{ key: it.application_key }}
                search={{ tab: "production" }}
                className="font-medium no-underline"
              >
                {it.application}
              </Link>{" "}
              <ThirdPartyLabel origin={it.application_origin} />
              <span className="block text-muted">
                {tr("governance.vulnerabilities.servizio", { servizio: it.service ?? "—" })}
                {it.criticality && (
                  <>
                    {" "}
                    · <Criticality value={it.criticality} critical={it.dora} />
                  </>
                )}
              </span>
            </>
          ) : (
            <span className="text-muted">
              {it.service ?? "—"} {tr("governance.vulnerabilities.no_application")}
            </span>
          )}
          <WhereItRuns where={it.where} />
          <EnvironmentNote it={it} env={env} />
        </div>
        <div className={`min-w-0 text-[12.5px] ${narrow ? "col-start-2" : ""}`}>
          <span className="font-medium">{STAGE_NAME[it.stage] ?? it.stage}</span>
          <span className="block text-muted">
            {it.team ?? tr("governance.vulnerabilities.no_team")}
            {it.team_manual ? tr("governance.vulnerabilities.a_mano") : ""}
            {it.assignee ? ` · ${it.assignee}` : ""}
          </span>
          {it.exception && it.stage !== "exception" && (
            <span className="block text-flag">
              {tr("governance.vulnerabilities.exception_in_approval", { exception: it.exception })}
            </span>
          )}
        </div>
        <div className={`text-[12.5px] md:text-right ${narrow ? "col-start-2" : ""}`}>
          <Due it={it} soon={soon} />
        </div>
      </div>
      {open && <DetailPanel id={it.id} canAct={canAct} canSecure={canSecure} />}
    </li>
  );
}

type StageTab = "open" | "exception" | "closed";
const STAGE_TABS: { key: StageTab; label: string }[] = [
  {
    key: "open",
    get label() {
      return tr("governance.vulnerabilities.to_fix_2");
    },
  },
  {
    key: "exception",
    get label() {
      return tr("governance.vulnerabilities.under_exception");
    },
  },
  {
    key: "closed",
    get label() {
      return tr("governance.vulnerabilities.closed_and_resolved");
    },
  },
];

// ---------------------------------------------------------------------
// Azioni in blocco

type Panel = null | "assign" | "exception" | "false_positive" | "resolve" | "reopen";
type BulkDone = { changed: number; skipped: number; notes: string[]; reserved?: number };

/** I pulsanti delle azioni e le finestre che aprono: servono alla barra di selezione e al dettaglio di una vulnerabilità. */
/** `current` è lo stadio della singola vulnerabilità aperta nel dettaglio: toglie i passi già fatti. */
function Azioni({
  ids,
  canSecure,
  stage,
  current,
  onDone,
  lead,
  trail,
}: {
  ids: string[];
  canSecure: boolean;
  stage: StageTab;
  current?: string;
  onDone: (msg: string) => void;
  lead?: ReactNode;
  trail?: ReactNode;
}) {
  const qc = useQueryClient();
  const [panel, setPanel] = useState<Panel>(null);
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["vuln"] });
    qc.invalidateQueries({ queryKey: ["vuln-item"] });
  };
  const done = (r: BulkDone) => {
    refresh();
    const notes = [
      ...r.notes,
      ...(r.reserved ? [tr("governance.vulnerabilities.confidential", { count: r.reserved })] : []),
    ];
    onDone(
      tr("governance.vulnerabilities.n_changed", {
        count: r.changed,
        extra: r.skipped ? tr("governance.vulnerabilities.no", { skipped: r.skipped, notes: notes.join(" ") }) : "",
      }),
    );
  };
  const act = useMutation({ mutationFn: (action: string) => vulnApi.bulk({ ids, action }), onSuccess: done });
  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        {lead}
        {stage === "closed" ? (
          <button type="button" className="btn btn-primary py-1.5" onClick={() => setPanel("reopen")}>
            {tr("governance.vulnerabilities.riapri")}
          </button>
        ) : (
          <>
            {current !== "taken" && current !== "in_progress" && (
              <button
                type="button"
                className="btn btn-primary py-1.5"
                disabled={act.isPending}
                onClick={() => act.mutate("take")}
              >
                {tr("governance.vulnerabilities.take_over")}
              </button>
            )}
            {current !== "in_progress" && (
              <button
                type="button"
                className={`btn py-1.5 ${current === "taken" ? "btn-primary" : ""}`}
                disabled={act.isPending}
                onClick={() => act.mutate("start")}
              >
                {tr("governance.vulnerabilities.in_fix")}
              </button>
            )}
            <button type="button" className="btn py-1.5" onClick={() => setPanel("assign")}>
              {tr("governance.vulnerabilities.assegna")}
            </button>
            {/* Nel dettaglio l'eccezione si chiede da «Lavoro e azioni collegate», col motivo già avviato: qui resta solo per più vulnerabilità insieme. */}
            {current === undefined && (
              <button type="button" className="btn py-1.5" onClick={() => setPanel("exception")}>
                {tr("governance.vulnerabilities.request_exception")}
              </button>
            )}
            <button type="button" className="btn py-1.5" onClick={() => setPanel("resolve")}>
              {tr("governance.vulnerabilities.risolta")}
            </button>
            <button type="button" className="btn py-1.5" onClick={() => setPanel("false_positive")}>
              {tr("governance.vulnerabilities.false_positive")}
            </button>
          </>
        )}
        {trail}
      </div>
      <ErrorNote error={act.error} />
      {panel === "assign" && (
        <AssignDialog
          ids={ids}
          onClose={() => setPanel(null)}
          onDone={(r) => {
            setPanel(null);
            done(r);
          }}
        />
      )}
      {panel === "exception" && (
        <ExceptionDialog
          ids={ids}
          onClose={() => setPanel(null)}
          onDone={(msg) => {
            setPanel(null);
            refresh();
            onDone(msg);
          }}
        />
      )}
      {(panel === "false_positive" || panel === "resolve" || panel === "reopen") && (
        <NoteDialog
          ids={ids}
          action={panel}
          canSecure={canSecure}
          onClose={() => setPanel(null)}
          onDone={(r) => {
            setPanel(null);
            done(r);
          }}
        />
      )}
    </>
  );
}

function BulkBar({
  ids,
  canAct,
  canSecure,
  stage,
  onDone,
  onClear,
}: {
  ids: string[];
  canAct: boolean;
  canSecure: boolean;
  stage: StageTab;
  onDone: (msg: string) => void;
  onClear: () => void;
}) {
  if (ids.length === 0 || !canAct) return null;
  return (
    <div
      className="sticky bottom-0 z-20 flex flex-col gap-2 border-t-2 border-rule bg-bg px-3 py-3 md:px-4"
      role="region"
      aria-label={tr("governance.vulnerabilities.actions_on_selected_vulnerabilities")}
    >
      <Azioni
        ids={ids}
        canSecure={canSecure}
        stage={stage}
        onDone={onDone}
        lead={
          <span className="mr-1 text-[13px] font-semibold tabular">
            {tr("governance.vulnerabilities.n_selected", { count: ids.length })}
          </span>
        }
        trail={
          <button type="button" className="ml-auto text-[12.5px] text-muted underline hover:text-fg" onClick={onClear}>
            {tr("governance.vulnerabilities.deselect")}
          </button>
        }
      />
    </div>
  );
}

function NoteDialog({
  ids,
  action,
  canSecure,
  onClose,
  onDone,
}: {
  ids: string[];
  action: "false_positive" | "resolve" | "reopen";
  canSecure: boolean;
  onClose: () => void;
  onDone: (r: BulkDone) => void;
}) {
  const [note, setNote] = useState("");
  const fp = action === "false_positive";
  const reopen = action === "reopen";
  const required = fp || reopen;
  const m = useMutation({ mutationFn: () => vulnApi.bulk({ ids, action, note }), onSuccess: onDone });
  return (
    <Dialog
      title={
        reopen
          ? tr("governance.vulnerabilities.reopen_title")
          : fp
            ? tr("governance.vulnerabilities.false_positive_2")
            : tr("governance.vulnerabilities.mark_as_resolved")
      }
      onClose={onClose}
    >
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">
            {reopen
              ? tr("governance.vulnerabilities.why_reopen")
              : fp
                ? tr("governance.vulnerabilities.why_it_is_a_false_positive")
                : tr("governance.requirements.what_was_done_optional")}
          </span>
          <textarea
            className="field min-h-20"
            required={required}
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
        </label>
        {action === "resolve" && (
          <p className="m-0 text-[12.5px] text-muted">
            {tr("governance.vulnerabilities.stays_resolved_while_it_appears_in")}
          </p>
        )}
        {!reopen && !canSecure && (
          <p className="m-0 text-[12.5px] text-muted">
            {fp
              ? tr("governance.vulnerabilities.fp_confidential")
              : tr("governance.vulnerabilities.confidential_critical")}
          </p>
        )}
        {reopen && <p className="m-0 text-[12.5px] text-muted">{tr("governance.vulnerabilities.reopen_help")}</p>}
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || (required && !note.trim())}>
            {reopen ? tr("governance.vulnerabilities.reopen_confirm") : tr("governance.vulnerabilities.conferma")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

function plusDays(n: number): string {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return d.toISOString().slice(0, 10);
}

function ExceptionDialog({
  ids,
  onClose,
  onDone,
}: {
  ids: string[];
  onClose: () => void;
  onDone: (msg: string) => void;
}) {
  const cfg = useQuery({ queryKey: ["vuln-config"], queryFn: vulnApi.config });
  const maxDays = cfg.data?.policy.max_exception_days ?? 180;
  const [reason, setReason] = useState("");
  const [comp, setComp] = useState("");
  const [until, setUntil] = useState(plusDays(30));
  const [risk, setRisk] = useState("");
  const [kind, setKind] = useState<"exception" | "remediation_plan">("exception");
  const [steps, setSteps] = useState<{ action: string; due: string }[]>([{ action: "", due: plusDays(14) }]);
  const plan = kind === "remediation_plan";
  const stepsOk = !plan || (steps.length > 0 && steps.every((x) => x.action.trim() && x.due && x.due <= until));
  const setStep = (i: number, v: Partial<{ action: string; due: string }>) =>
    setSteps((l) => l.map((x, j) => (j === i ? { ...x, ...v } : x)));
  const m = useMutation({
    mutationFn: () =>
      vulnApi.requestException({ ids, reason, until, compensating: comp, risk, kind, steps: plan ? steps : undefined }),
    onSuccess: (r) =>
      onDone(
        tr("governance.vulnerabilities.requested_exceptions_now_awaiting", {
          count: r.items.length,
          keys: r.items.map((e) => e.key).join(", "),
        }),
      ),
  });
  return (
    <Dialog title={tr("governance.vulnerabilities.request_an_exception")} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted">
          {plan
            ? tr("waivers.piano.intro", { count: ids.length })
            : tr("governance.vulnerabilities.exception_accepts_risk", { count: ids.length })}
        </p>
        <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
          <legend className="label mb-1">{tr("waivers.piano.tipo")}</legend>
          {(["exception", "remediation_plan"] as const).map((k) => (
            <label key={k} className="flex items-start gap-2">
              <input type="radio" name="exc-kind" className="mt-1" checked={kind === k} onChange={() => setKind(k)} />
              <span>
                <span className="font-medium">
                  {tr(k === "exception" ? "waivers.piano.tipo.eccezione" : "waivers.piano.tipo.piano")}
                </span>
                <span className="block text-[12.5px] text-muted">
                  {tr(k === "exception" ? "waivers.piano.tipo.eccezione.aiuto" : "waivers.piano.tipo.piano.aiuto")}
                </span>
              </span>
            </label>
          ))}
        </fieldset>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.requirements.motivazione")}</span>
          <textarea
            className="field min-h-24"
            required
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder={tr("governance.vulnerabilities.why_not_fixed_now")}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.vulnerabilities.compensating_measures_optional")}</span>
          <textarea
            className="field min-h-16"
            value={comp}
            onChange={(e) => setComp(e.target.value)}
            placeholder={tr("governance.vulnerabilities.for_example_component_unreachable")}
          />
        </label>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">
              {plan ? tr("waivers.piano.obiettivo") : tr("governance.compliance.valid_until")}
            </span>
            <input
              className="field"
              type="date"
              required
              min={plusDays(1)}
              max={plusDays(maxDays)}
              value={until}
              onChange={(e) => setUntil(e.target.value)}
            />
            <span className="text-[12px] text-muted">{tr("governance.vulnerabilities.at_most_days", { maxDays })}</span>
          </label>
          <RiskChoice label={tr("governance.vulnerabilities.register_risk_optional")} value={risk} onChange={setRisk} />
        </div>
        {plan && (
          <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
            <legend className="label mb-1">{tr("waivers.piano.tappe")}</legend>
            {steps.map((x, i) => (
              <div key={i} className="grid grid-cols-1 items-end gap-2 sm:grid-cols-[minmax(0,1fr)_160px_auto]">
                <label className="flex flex-col gap-1">
                  <span className="text-[12px] text-muted">
                    {tr("waivers.piano.tappa", { n: i + 1 })} · {tr("waivers.piano.azione")}
                  </span>
                  <input
                    className="field"
                    required
                    value={x.action}
                    onChange={(e) => setStep(i, { action: e.target.value })}
                  />
                </label>
                <label className="flex flex-col gap-1">
                  <span className="text-[12px] text-muted">{tr("waivers.piano.within")}</span>
                  <input
                    className="field"
                    type="date"
                    required
                    min={plusDays(1)}
                    max={until}
                    value={x.due}
                    onChange={(e) => setStep(i, { due: e.target.value })}
                  />
                </label>
                {steps.length > 1 && (
                  <button
                    type="button"
                    className="btn touch-44"
                    onClick={() => setSteps((l) => l.filter((_, j) => j !== i))}
                  >
                    {tr("waivers.piano.drop")}
                  </button>
                )}
              </div>
            ))}
            <button
              type="button"
              className="btn self-start"
              onClick={() => setSteps((l) => [...l, { action: "", due: until }])}
            >
              {tr("waivers.piano.add")}
            </button>
            {!stepsOk && <p className="m-0 text-[12.5px] text-muted">{tr("waivers.piano.serveTappa")}</p>}
          </fieldset>
        )}
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || !reason.trim() || !stepsOk}>
            {tr("governance.requirements.request_approval")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

// ---------------------------------------------------------------------
// Registro delle eccezioni

function ExceptionsRegistry({ canAct }: { canAct: boolean }) {
  const qc = useQueryClient();
  const [status, setStatus] = useState("");
  const registry = useHistoryPage(status);
  const q = useQuery({
    queryKey: ["vuln", "exceptions", status, registry.params],
    queryFn: () => vulnApi.exceptions(status, registry.params),
  });
  const [link, setLink] = useState<Exception | null>(null);
  const revoke = useMutation({
    mutationFn: (v: { id: string; reason: string }) => vulnApi.revoke(v.id, v.reason),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["vuln"] }),
  });
  const stepDone = useMutation({
    mutationFn: (id: string) => waiversApi.stepDone(id, ""),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["vuln"] }),
  });
  const items = q.data?.items ?? [];
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.vulnerabilities.exceptions")}>
      <SectionTitle
        aside={
          <Select
            aria-label={tr("governance.vulnerabilities.exceptions_status")}
            className="field w-auto py-1 text-[12.5px]"
            value={status}
            onChange={(e) => setStatus(e.target.value)}
          >
            <option value="">{tr("governance.risks.tutte")}</option>
            {Object.entries(EXC_STATUS).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
        }
      >
        {tr("governance.vulnerabilities.vulnerability_exceptions")}
      </SectionTitle>
      <ErrorNote error={q.error || revoke.error || stepDone.error} />
      {registry.controls(q.data?.page.total, q.isFetching)}
      {q.data && items.length === 0 && (
        <p className="m-0 text-muted">
          {tr(
            status
              ? "governance.vulnerabilities.no_exception_in_status"
              : canAct
                ? "governance.vulnerabilities.no_exception_requested_from"
                : "governance.vulnerabilities.no_exception",
          )}
        </p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((e) => (
          <li
            key={e.id}
            className="grid grid-cols-1 gap-x-4 gap-y-1 border-b border-hair py-3 md:grid-cols-[90px_minmax(0,1.2fr)_minmax(0,1.5fr)_170px]"
          >
            <span className="flex flex-col">
              <span className="font-mono text-[13px] font-semibold">{e.key}</span>
              {e.kind === "remediation_plan" && (
                <span className="text-[12px] font-semibold text-muted">{tr("waivers.piano.tipo.piano")}</span>
              )}
            </span>
            <span className="min-w-0 text-[12.5px]">
              <Link
                to="/e/$key"
                params={{ key: e.application_key }}
                search={{ tab: "approvals" }}
                className="font-medium"
              >
                {e.application}
              </Link>
              <span className="block text-muted">
                {tr("governance.vulnerabilities.n_vulnerabilities", { count: e.findings })}{" "}
                {tr("governance.vulnerabilities.the_most_severe", { p: SEV_NAME[e.worst] ?? e.worst })}
              </span>
              <span className="block text-muted">
                {tr("governance.vulnerabilities.requested_by")} {e.requested_by ?? "—"} · {ago(e.requested_at)}
              </span>
            </span>
            <div className="min-w-0 text-[12.5px]">
              <Markdown text={e.reason} />
              {e.compensating && (
                <div className="text-muted">
                  <Markdown text={tr("governance.vulnerabilities.misure", { compensating: e.compensating })} />
                </div>
              )}
              {(e.class_name || (e.renewal_count ?? 0) > 0 || e.renewal_of) && (
                <span className="block text-muted">
                  {[
                    e.class_name ? tr("waivers.piano.classe", { name: e.class_name }) : "",
                    e.max_renewals != null
                      ? tr("waivers.piano.renewals", { used: e.renewal_count ?? 0, max: e.max_renewals })
                      : (e.renewal_count ?? 0) > 0
                        ? tr("waivers.piano.renewalsNoMax", { used: e.renewal_count ?? 0 })
                        : "",
                    e.renewal_of ? tr("waivers.piano.renewalOf", { key: e.renewal_of }) : "",
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              )}
              {e.steps && e.steps.length > 0 && (
                <ol className="m-0 mt-1 flex list-none flex-col gap-1 p-0" aria-label={tr("waivers.piano.tappe")}>
                  {e.steps.map((st) => (
                    <li key={st.id} className="flex flex-wrap items-baseline gap-x-2">
                      <span className="tabular text-muted">{st.ordinal}.</span>
                      <span className={st.done ? "text-muted line-through" : ""}>{st.action}</span>
                      <span className={`tabular ${st.late && !st.done ? "font-semibold text-danger" : "text-muted"}`}>
                        {day(st.due)}
                        {st.late && !st.done ? ` · ${tr("waivers.piano.overdue")}` : ""}
                      </span>
                      {st.done ? (
                        <span className="text-ok">{tr("waivers.piano.fatta")}</span>
                      ) : canAct && e.status === "approved" ? (
                        <button
                          type="button"
                          className="text-[12px] text-accent underline"
                          disabled={stepDone.isPending}
                          onClick={() => stepDone.mutate(st.id)}
                        >
                          {tr("waivers.piano.markDone")}
                        </button>
                      ) : null}
                    </li>
                  ))}
                </ol>
              )}
              <span className="block">
                {e.risk_key ? (
                  <>
                    {tr("governance.vulnerabilities.risk_2")}{" "}
                    <Link to="/e/$key" params={{ key: e.risk_key }}>
                      {e.risk_key}
                    </Link>{" "}
                    <span className="text-muted">{e.risk_title}</span>
                  </>
                ) : (
                  <span className="text-muted">{tr("governance.vulnerabilities.no_risk_linked")}</span>
                )}
                {canAct && ["pending", "approved"].includes(e.status) && (
                  <>
                    {" "}
                    <button type="button" className="ml-2 text-[12px] text-accent underline" onClick={() => setLink(e)}>
                      {e.risk_key ? tr("governance.vulnerabilities.cambia") : tr("governance.vulnerabilities.collega")}
                    </button>
                  </>
                )}
              </span>
            </div>
            <span className="text-[12.5px] md:text-right">
              <span
                className={`font-semibold ${e.status === "approved" ? "text-ok" : e.status === "pending" ? "text-flag" : "text-muted"}`}
              >
                {EXC_STATUS[e.status]}
              </span>
              <span className="block text-muted tabular">
                {tr("governance.vulnerabilities.until_date_2", { day: day(e.until) })}
                {e.status === "approved" && e.days_left >= 0
                  ? tr("governance.vulnerabilities.giorni", { count: e.days_left })
                  : ""}
              </span>
              {e.status === "pending" && e.waiting.length > 0 && (
                <span className="block text-muted">
                  {tr("governance.vulnerabilities.awaits")} {e.waiting.join(", ")}
                </span>
              )}
            </span>
            {canAct && ["pending", "approved"].includes(e.status) && (
              <div className="md:col-span-full md:justify-self-end">
                <ConfirmReason
                  label={tr("governance.vulnerabilities.revoca")}
                  question={tr("governance.vulnerabilities.revoke_the_exception_the_vulnerabilities", { key: e.key })}
                  confirmLabel={tr("governance.vulnerabilities.revoca")}
                  reasonLabel={tr("governance.vulnerabilities.revoke_reason")}
                  disabled={revoke.isPending}
                  onConfirm={(reason) => revoke.mutate({ id: e.id, reason })}
                />
              </div>
            )}
          </li>
        ))}
      </ul>
      {link && <RiskLinkDialog e={link} onClose={() => setLink(null)} />}
    </section>
  );
}

function RiskLinkDialog({ e, onClose }: { e: Exception; onClose: () => void }) {
  const qc = useQueryClient();
  const [risk, setRisk] = useState(e.risk_key ?? "");
  const m = useMutation({
    mutationFn: () => vulnApi.setRisk(e.id, risk),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["vuln"] });
      onClose();
    },
  });
  return (
    <Dialog title={tr("governance.vulnerabilities.risk_linked_to", { key: e.key })} onClose={onClose}>
      <form
        className="flex flex-col gap-3"
        onSubmit={(ev) => {
          ev.preventDefault();
          m.mutate();
        }}
      >
        <RiskChoice
          label={tr("governance.vulnerabilities.register_risk")}
          value={risk}
          title={e.risk_title}
          onChange={setRisk}
        />
        <span className="text-[12px] text-muted">{tr("governance.vulnerabilities.link_merges_risk")}</span>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending}>
            {tr("governance.compliancesections.salva")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

// ---------------------------------------------------------------------
// La pagina

const PAGE = 25;

/** Le viste di dettaglio: si aprono da «Vulnerabilità» (devsecops/Interventions.tsx), che dice che cosa fare. */
const SCHEDE: { key: Vista; label: string }[] = [
  {
    key: "list",
    get label() {
      return tr("panels.vul.vai.elenco");
    },
  },
  {
    key: "cve",
    get label() {
      return tr("panels.vul.vai.cve");
    },
  },
  {
    key: "fixes",
    get label() {
      return tr("panels.vul.vai.fixes");
    },
  },
  {
    key: "exceptions",
    get label() {
      return tr("panels.vul.vai.exceptions");
    },
  },
  {
    key: "campaigns",
    get label() {
      return tr("panels.vul.vai.campagne");
    },
  },
  {
    key: "operations",
    get label() {
      return tr("panels.vul.vai.operazioni");
    },
  },
];

export function VulnerabilitiesPage() {
  const narrow = useNarrow();
  const search = useSearch({ strict: false }) as VulnSearch;
  const navigate = useNavigate();
  // Chi non legge le vulnerabilità (lettura per modulo) ha l'elenco di quelle che segue (assegnate a lui, o dei
  // team di cui è referente): ci arriva da «Da fare». Il referente ha anche le eccezioni e i piani del suo team,
  // a cui arriva dalle Scadenze. Le altre viste e il cruscotto sono di chi le legge.
  const me = useMe().data;
  const only = !featureOn(me, "operations");
  const tenant = me?.active_tenant;
  const canRead = reads(tenant?.permissions ?? [], "vuln.read");
  const leadsTeam = !canRead && !!tenant?.leads_team;
  const view: Vista =
    only && search.view === "operations"
      ? "list"
      : canRead
        ? (search.view ?? "list")
        : leadsTeam && search.view === "exceptions"
          ? "exceptions"
          : "list";
  const openCve = search.cve ?? "";
  const openFx = search.fx ?? "";
  const openCmp = search.cmp ?? "";
  // La vista, la CVE e la correzione aperte stanno nell'indirizzo: si condividono e tornano con «indietro».
  const go = (v: Vista, open = "") => navigate({ to: "/devsecops/vulnerabilities", search: openView(search, v, open) });
  const setView = (v: Vista) => {
    if (v !== view) go(v);
  };
  const [fixStage, setFixStage] = useState<FixStage>("open");
  // L'ambiente guardato: ricordato per la sessione, «*» (tutti) in partenza; «Azzera i filtri» non lo tocca.
  const { env, setEnv, envs } = useEnvironment();
  const envProd = envs.find((e) => e.name.toLowerCase() === env.toLowerCase())?.production ?? false;
  // Si guardano in partenza le applicazioni sviluppate da noi; il software di terze parti (migliaia di
  // voci) le sommergerebbe. Un link su un'applicazione o una CVE precisa le guarda tutte (sourceOf).
  const remembered = useSource({ chiave: "regia.vulnerabilita.origine", fallback: "internal" });
  const origine = sourceOf(search, remembered.origine);
  const rewrite = (next: VulnSearch) => navigate({ to: "/devsecops/vulnerabilities", search: next, replace: true });
  const filter = (change: Partial<VulnSearch>) => rewrite(withFilter(search, change, origine));
  const setSource = (o: typeof origine) => {
    remembered.setSource(o);
    rewrite(withFilter(search, {}, o));
  };
  const [team, setTeam] = useState("");
  const [mine, setMine] = useState(false);
  const [kev, setKev] = useState(false);
  const app = search.app ?? "";
  const severity = search.severity ?? "";
  const sevs = severity ? severity.split(",") : [];
  const text = search.q ?? "";
  const [typed, setTyped] = useAddressText(text, (q) => filter({ q: q.trim() ? q : undefined }), 300);
  // Il tipo sta nell'indirizzo: un avviso su un segreto apre l'elenco già ristretto.
  const kind = isKind(search.category) ? search.category : "";
  const stage = STAGE_TABS.find((x) => view === "list" && x.key === search.stage)?.key ?? "open";
  const sort = (view === "list" && search.sort) || "";
  const [cveDue, setCveDue] = useState<"" | "overdue">("");
  const [due, setDue] = useState("");
  const [sel, setSel] = useState<string[]>([]);
  const [openId, setOpenId] = useState<string | null>(null);
  const [msg, setMsg] = useState("");
  const [showFilters, setShowFilters] = useState(false);
  const base: Filters = { team, application: app, severity, q: text, mine, origin: origine };
  const dashF: Filters = { ...base, env };
  // Il cruscotto del server dà le scelte dei filtri, i permessi e i giorni della scadenza vicina.
  const dash = useQuery({
    queryKey: ["vuln", "dashboard", dashF],
    queryFn: () => vulnApi.dashboard(dashF),
    placeholderData: keepPreviousData,
    enabled: canRead,
  });
  const filters: Filters = {
    ...dashF,
    category: view === "list" ? kind || "all" : undefined,
    kev,
    stage,
    due: stage === "open" ? due : "",
    sort,
  };
  const history = useHistoryPage(filters, PAGE);
  const listF = { ...filters, ...history.params };
  const list = useQuery({
    queryKey: ["vuln", "items", listF],
    queryFn: () => vulnApi.items(listF),
    enabled: view === "list",
  });
  const d: Dashboard | undefined = dash.data;
  const soon = d?.kpis.soon_days ?? 7;
  useEffect(
    () => setSel([]),
    [history.params.offset, team, app, severity, text, mine, kev, kind, origine, stage, due, sort, env],
  );
  const items = list.data?.items ?? [];
  // Una riga può valere più vulnerabilità (la stessa CVE su più pacchetti): si seleziona tutto il gruppo.
  const righe = useMemo(() => mergeSameCVE(items), [items]);
  const toggleGroup = (ids: string[]) =>
    setSel((s) => (ids.every((i) => s.includes(i)) ? s.filter((x) => !ids.includes(x)) : [...new Set([...s, ...ids])]));
  const allSel = items.length > 0 && items.every((i) => sel.includes(i.id));
  // Correzioni e Operazioni si restringono solo per applicazione e testo: gli altri filtri lì non ci sono.
  const everyFilter = view === "list" || view === "cve";
  const withFilters = everyFilter || view === "fixes" || view === "operations";
  const filtered = !!(app || text || (everyFilter && (team || severity || mine || kev)) || (view === "list" && kind));
  // Un elenco vuoto per l'origine o l'ambiente scelti non vuol dire che non c'è niente: si conta anche altrove.
  const empty = view === "list" && list.data?.total === 0;
  const wider = useQuery({
    queryKey: ["vuln", "items", "wider", filters],
    queryFn: () => vulnApi.items({ ...filters, origin: "", env: ALL_ENVS, limit: 1, offset: 0 }),
    enabled: empty && (!!origine || env !== ALL_ENVS),
  });
  const elsewhere = empty ? (wider.data?.distinct ?? 0) : 0;
  // Con una CVE aperta il titolo è il suo codice, non quello dello strumento di ricerca.
  // Chi vede solo le sue non ha un «elenco completo»: il titolo è quello della pagina.
  const titolo = !canRead
    ? tr("governance.vulnerabilities.vulnerabilita")
    : view === "cve" && openCve
      ? openCve
      : (SCHEDE.find((s) => s.key === view)?.label ?? "");
  return (
    <>
      <PageHeader path={crumbs("devsecops", "vulnerabilities")} title={titolo} />
      <DevsecopsTabs />
      <div className="flex max-w-[1400px] flex-col gap-5 px-4 pt-5 pb-24 md:px-7">
        {!canRead && (
          <p
            className="m-0 max-w-3xl border-l-2 border-hair pl-3 text-[13px] text-muted"
            role="note"
            data-testid="vulnerabilita-parziale"
          >
            {tr("reads.vulns.partial")}
          </p>
        )}
        {canRead && (
          <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
            <Link to="/devsecops/vulnerabilities" className="text-accent underline" data-testid="torna-interventi">
              {tr("panels.vul.torna")}
            </Link>
            {/* Quello che uno scanner non trova (penetration test, audit) lo aggiunge chi fa sicurezza. */}
            {view === "list" && d?.can_secure && (
              <div className="flex flex-wrap gap-2">
                <ImportResults onDone={setMsg} />
                <NewFinding onDone={(r) => setMsg(tr("findings.recorded", { code: r.cve }))} />
              </div>
            )}
          </div>
        )}
        {(canRead || leadsTeam) && (
          <nav
            aria-label={tr("governance.vulnerabilities.vista")}
            className="flex flex-wrap gap-1.5"
            data-testid="vulnerabilita-viste"
          >
            {SCHEDE.filter((s) => !only || s.key !== "operations")
              .filter((s) => canRead || s.key === "list" || s.key === "exceptions")
              .map(({ key, label }) => (
                <button
                  key={key}
                  type="button"
                  aria-pressed={view === key}
                  onClick={() => setView(key)}
                  className={`cursor-pointer border px-2.5 py-1 text-[13.5px] max-md:min-h-[44px] ${view === key ? "border-fg bg-fg font-semibold text-bg" : "border-hair bg-transparent text-fg hover:bg-sel"}`}
                >
                  {!canRead && key === "list"
                    ? tr("reads.vulns.tab.followed")
                    : !canRead && key === "exceptions"
                      ? tr("reads.vulns.tab.teamExceptions")
                      : label}
                </button>
              ))}
          </nav>
        )}
        <ErrorNote error={dash.error} />

        {withFilters && (
          <>
            {/* Sul telefono i filtri stanno dietro un pulsante. */}
            <button
              type="button"
              className="btn min-h-[44px] justify-center self-start md:hidden"
              aria-expanded={showFilters}
              aria-controls="filtri-vulnerabilita"
              onClick={() => setShowFilters((v) => !v)}
            >
              {tr("governance.vulnerabilities.filtri")}
              {filtered ? tr("governance.vulnerabilities.active_pl") : ""}
            </button>
            <section
              id="filtri-vulnerabilita"
              aria-label={tr("governance.vulnerabilities.filtri")}
              className={`${showFilters ? "flex" : "max-md:hidden md:flex"} flex-col gap-2.5 border-b border-hair pb-4`}
            >
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,0.8fr)_minmax(0,1.2fr)_auto]">
                {everyFilter && (
                  <label className="flex flex-col gap-1">
                    <span className="label text-muted">{tr("governance.requirements.team")}</span>
                    <Select className="field py-1.5" value={team} onChange={(e) => setTeam(e.target.value)}>
                      <option value="">{tr("governance.vulnerabilities.tutti_i_team")}</option>
                      <option value="none">{tr("governance.vulnerabilities.no_team")}</option>
                      {d?.filters.teams.map((t) => (
                        <option key={t.id} value={t.id}>
                          {t.name}
                        </option>
                      ))}
                    </Select>
                  </label>
                )}
                <label className="flex flex-col gap-1">
                  <span className="label text-muted">{tr("governance.requirements.applicazione")}</span>
                  <Select
                    className="field py-1.5"
                    value={d?.filters.applications.find((t) => t.key === app)?.id ?? app}
                    onChange={(e) => filter({ app: e.target.value || undefined })}
                  >
                    <option value="">{tr("governance.vulnerabilities.all_applications")}</option>
                    {d?.filters.applications.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.name}
                      </option>
                    ))}
                  </Select>
                </label>
                {everyFilter && <SourceFilter origine={origine} setSource={setSource} />}
                {view === "list" && <KindFilter value={kind} onChange={(k) => filter({ category: k || undefined })} />}
                <label className="flex flex-col gap-1">
                  <span className="label text-muted">{tr("governance.risks.cerca")}</span>
                  <input
                    className="field py-1.5"
                    type="search"
                    placeholder={tr("governance.vulnerabilities.cve_package_service")}
                    value={typed}
                    onChange={(e) => setTyped(e.target.value)}
                  />
                </label>
                {everyFilter && (
                  <div className="flex flex-col justify-end gap-1.5 pb-1 text-[13px]">
                    <label className="flex items-center gap-2">
                      <input
                        type="checkbox"
                        className="size-4"
                        checked={mine}
                        onChange={(e) => setMine(e.target.checked)}
                      />
                      {tr("governance.vulnerabilities.only_those_assigned_to_me")}
                    </label>
                    <label className="flex items-center gap-2" title={tr("vulnerabilities.kev.title")}>
                      <input
                        type="checkbox"
                        className="size-4"
                        checked={kev}
                        onChange={(e) => setKev(e.target.checked)}
                      />
                      {tr("vulnerabilities.filtro.only_exploited")}
                    </label>
                  </div>
                )}
              </div>
              {everyFilter && (
                <div
                  className="flex flex-wrap items-center gap-2"
                  role="group"
                  aria-label={tr("governance.vulnerabilities.gravita")}
                >
                  <span className="label text-muted">{tr("governance.vulnerabilities.gravita")}</span>
                  {SEVERITIES.map((key) => {
                    const on = sevs.includes(key);
                    return (
                      <button
                        key={key}
                        type="button"
                        aria-pressed={on}
                        onClick={() =>
                          filter({ severity: (on ? sevs.filter((x) => x !== key) : [...sevs, key]).join(",") })
                        }
                        className={`inline-flex cursor-pointer items-center gap-1.5 border px-2 py-1 text-[12.5px] font-semibold ${on ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}
                      >
                        <span aria-hidden="true" className={`inline-block size-2.5 ${SEV_MARK[key]}`} />
                        {SEV_NAME[key]}
                      </button>
                    );
                  })}
                </div>
              )}
              {filtered && (
                <button
                  type="button"
                  className="self-start text-[12.5px] text-muted underline hover:text-fg"
                  onClick={() => {
                    setTeam("");
                    setTyped("");
                    setMine(false);
                    setKev(false);
                    rewrite(withoutFilters(search, origine));
                  }}
                >
                  {tr("governance.vulnerabilities.reset_filters")}
                </button>
              )}
              {view === "list" && (
                <div className="flex flex-col gap-1 md:flex-row md:flex-wrap md:items-center md:gap-x-4">
                  <ChosenEnvironment env={env} setEnv={setEnv} envs={envs} />
                  <p className="m-0 text-[12.5px] text-muted" data-testid="numeri-di" aria-live="polite">
                    {env === ALL_ENVS
                      ? tr("environments.vuln.numbers_of_all")
                      : envProd
                        ? tr("environments.vuln.numbers_of_prod", { env })
                        : tr("environments.vuln.numbers_of", { env })}
                  </p>
                </div>
              )}
            </section>
          </>
        )}

        {view === "exceptions" && (
          <div className="flex flex-col gap-8">
            <p className="m-0 max-w-3xl text-[12.5px] text-muted" data-testid="decisioni-spiega">
              {canRead ? tr("vulnerabilities.schede.decisions_explain") : tr("reads.vulns.exceptions.team")}
            </p>
            <ExceptionsRegistry canAct={!!d?.can_act} />
            {canRead && <StatementsRegistry canAct={!!d?.can_act} />}
          </div>
        )}
        {view === "fixes" && (
          <Fixes
            base={{ application: app, q: text }}
            stage={fixStage}
            setStage={setFixStage}
            openFx={openFx}
            onOpen={(fx) => go("fixes", fx)}
          />
        )}
        {view === "operations" && (
          <Operations
            base={{ application: app, q: text }}
            openOp={search.op ?? ""}
            onOpen={(op) => go("operations", op)}
          />
        )}
        {view === "campaigns" && <VulnCampaigns openCmp={openCmp} onOpen={(c) => go("campaigns", c)} />}
        {view === "cve" && (
          <PerCVE
            base={{ ...base, kev }}
            stage={(search.stage ?? "") as CVEStage}
            setStage={(x) => filter({ stage: x || undefined })}
            due={cveDue}
            setDue={setCveDue}
            sort={(search.sort ?? "") as CVEFilters["sort"]}
            setSort={(x) => filter({ sort: x || undefined })}
            soon={soon}
            openCve={openCve}
            onOpen={(c) => go("cve", c)}
          />
        )}

        {view === "list" && (
          <section
            className="flex min-w-0 flex-col gap-2"
            aria-label={tr("governance.vulnerabilities.vulnerability_list")}
          >
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
              <div role="group" aria-label={tr("governance.vulnerabilities.stadio")} className="flex flex-wrap gap-1">
                {STAGE_TABS.map((t) => (
                  <button
                    key={t.key}
                    type="button"
                    aria-pressed={stage === t.key}
                    onClick={() => filter({ stage: t.key === "open" ? undefined : t.key })}
                    className={`cursor-pointer border px-2.5 py-1 text-[12.5px] font-semibold ${stage === t.key ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}
                  >
                    {t.label}
                  </button>
                ))}
              </div>
              {stage === "open" && (
                <label className="flex items-center gap-2 text-[12.5px]">
                  <span className="label text-muted">{tr("governance.requirements.scadenza")}</span>
                  <Select className="field w-auto py-1" value={due} onChange={(e) => setDue(e.target.value)}>
                    <option value="">{tr("governance.risks.tutte")}</option>
                    <option value="overdue">{tr("governance.vulnerabilities.past_deadline")}</option>
                    <option value="soon">{tr("governance.vulnerabilities.in_scadenza")}</option>
                    <option value="nosla">{tr("governance.vulnerabilities.no_sla_2")}</option>
                  </Select>
                </label>
              )}
              <label className="flex items-center gap-2 text-[12.5px]">
                <span className="label text-muted">{tr("governance.vulnerabilities.ordina")}</span>
                <Select
                  className="field w-auto py-1"
                  value={sort}
                  onChange={(e) => filter({ sort: e.target.value || undefined })}
                >
                  <option value="">{tr("governance.vulnerabilities.per_deadline")}</option>
                  <option value="severity">{tr("governance.vulnerabilities.per_severity")}</option>
                  <option value="age">{tr("governance.vulnerabilities.per_age")}</option>
                  <option value="application">{tr("governance.vulnerabilities.per_application_2")}</option>
                </Select>
              </label>
              <span className="ml-auto text-[12.5px] text-muted tabular" aria-live="polite">
                {list.data
                  ? tr("governance.vulnerabilities.n_vulnerabilities", { count: list.data.distinct }) +
                    (list.data.total > list.data.distinct
                      ? tr("governance.vulnerabilities.n_rows", { n: list.data.total })
                      : "")
                  : ""}
              </span>
            </div>
            <ErrorNote error={list.error} />
            {list.data && list.data.total > PAGE && history.controls(list.data.total, list.isFetching)}
            {msg && (
              <p role="status" className="m-0 border-l-2 border-accent bg-sel px-3 py-2 text-[13px]">
                {msg}{" "}
                <button type="button" className="ml-2 text-[12px] text-muted underline" onClick={() => setMsg("")}>
                  {tr("governance.vulnerabilities.close")}
                </button>
              </p>
            )}
            {/* Chi vede le vulnerabilità senza poterle prendere in carico: chi lo fa e a chi chiedere il ruolo. */}
            {d && !d.can_secure && items.length > 0 && (
              <WhoCanDoIt perm="devsecops.vuln" what={tr("whoDoesWhat.what.vuln")} />
            )}
            {d?.can_act && items.length > 0 && (
              <label className="flex items-center gap-2 border-b-2 border-rule pb-1.5 text-[12.5px]">
                <input
                  type="checkbox"
                  className="size-4"
                  checked={allSel}
                  onChange={() => setSel(allSel ? [] : items.map((i) => i.id))}
                />
                <span className="label text-muted">
                  {tr("governance.vulnerabilities.select_those_in_view", { length: items.length })}
                </span>
              </label>
            )}
            {empty && (
              <div className="flex flex-col items-start gap-2 py-6 text-muted" data-testid="vulnerabilita-vuote">
                <p className="m-0">
                  {stage === "open" && !filtered && !due && !elsewhere
                    ? tr("governance.vulnerabilities.no_vulnerability_to_fix_the")
                    : tr("governance.vulnerabilities.no_vulnerability_with_these_filters")}
                  {elsewhere > 0 && ` ${tr("governance.vulnerabilities.elsewhere", { count: elsewhere })}`}
                </p>
                {elsewhere > 0 && (
                  <button
                    type="button"
                    className="btn"
                    onClick={() => {
                      setEnv(ALL_ENVS);
                      setSource("");
                    }}
                  >
                    {tr("governance.vulnerabilities.look_everywhere")}
                  </button>
                )}
              </div>
            )}
            <ul className="m-0 flex list-none flex-col p-0">
              {righe.map(({ principale: it, altri }) => (
                <Row
                  key={it.id}
                  it={it}
                  altri={altri}
                  soon={soon}
                  selected={[it, ...altri].every((x) => sel.includes(x.id))}
                  onSelect={() => toggleGroup([it, ...altri].map((x) => x.id))}
                  canAct={!!d?.can_act}
                  canSecure={!!d?.can_secure}
                  narrow={narrow}
                  open={openId === it.id}
                  onOpen={() => setOpenId((o) => (o === it.id ? null : it.id))}
                  env={env}
                />
              ))}
            </ul>
            {history.controls(list.data?.total, list.isFetching)}
          </section>
        )}
      </div>
      <BulkBar
        ids={view === "list" ? sel : []}
        canAct={!!d?.can_act}
        canSecure={!!d?.can_secure}
        stage={stage}
        onClear={() => setSel([])}
        onDone={(m) => {
          setMsg(m);
          setSel([]);
        }}
      />
    </>
  );
}
